/*
Copyright (c) 2026 Open-E, Inc.
All Rights Reserved.

Licensed under the Apache License, Version 2.0 (the "License"); you may
not use this file except in compliance with the License. You may obtain
a copy of the License at

     http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS, WITHOUT
WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied. See the
License for the specific language governing permissions and limitations
under the License.
*/

// Package deploy holds only tests. They read the manifests, the examples
// and the configurations under deploy/, and run the image's iscsiadm
// wrapper with fake tools. They need no cluster, no appliance and no host
// tool.
package deploy

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"gopkg.in/yaml.v2"

	jcom "github.com/open-e/joviandss-kubernetescsi/pkg/common"
)

// object is the part of a Kubernetes object that the tests read.
type object struct {
	Kind     string `yaml:"kind"`
	Metadata struct {
		Name string `yaml:"name"`
	} `yaml:"metadata"`
	Spec struct {
		// a PersistentVolumeClaim or a PersistentVolume
		AccessModes []string `yaml:"accessModes"`
		CSI         *struct {
			Driver string `yaml:"driver"`
			FsType string `yaml:"fsType"`
		} `yaml:"csi"`
		// a StatefulSet or a DaemonSet
		Template struct {
			Spec podSpec `yaml:"spec"`
		} `yaml:"template"`
		// a Pod
		podSpec `yaml:",inline"`
	} `yaml:"spec"`
}

type podSpec struct {
	Containers []container `yaml:"containers"`
	Volumes    []volume    `yaml:"volumes"`
}

type container struct {
	Name  string   `yaml:"name"`
	Image string   `yaml:"image"`
	Args  []string `yaml:"args"`
	Env   []struct {
		Name  string `yaml:"name"`
		Value string `yaml:"value"`
	} `yaml:"env"`
	VolumeMounts []struct {
		Name             string `yaml:"name"`
		MountPath        string `yaml:"mountPath"`
		MountPropagation string `yaml:"mountPropagation"`
	} `yaml:"volumeMounts"`
	SecurityContext struct {
		Privileged bool `yaml:"privileged"`
	} `yaml:"securityContext"`
}

type volume struct {
	Name     string `yaml:"name"`
	HostPath *struct {
		Path string `yaml:"path"`
		Type string `yaml:"type"`
	} `yaml:"hostPath"`
	PersistentVolumeClaim *struct {
		ClaimName string `yaml:"claimName"`
	} `yaml:"persistentVolumeClaim"`
}

// The manifests of the three sets: the iSCSI build, the NFS build and
// deploy/dev.
var (
	controllerManifests = []string{
		"joviandss/iscsi/joviandss-csi-controller.yaml",
		"joviandss/nfs/joviandss-csi-controller.yaml",
		"dev/controller.yaml",
	}
	nodeManifests = []string{
		"joviandss/iscsi/joviandss-csi-node.yaml",
		"joviandss/nfs/joviandss-csi-node.yaml",
		"dev/node.yaml",
	}
)

// objects reads every object of a manifest, a path under deploy/.
func objects(t *testing.T, path string) []object {
	t.Helper()
	f, err := os.Open(filepath.FromSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var objs []object
	dec := yaml.NewDecoder(f)
	for {
		var o object
		err := dec.Decode(&o)
		if errors.Is(err, io.EOF) {
			return objs
		}
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		if o.Kind != "" {
			objs = append(objs, o)
		}
	}
}

// containers gives the containers of the StatefulSets and DaemonSets of a
// manifest.
func containers(t *testing.T, path string) (cs []container, pod podSpec) {
	t.Helper()
	for _, o := range objects(t, path) {
		if o.Kind == "StatefulSet" || o.Kind == "DaemonSet" {
			pod = o.Spec.Template.Spec
			cs = append(cs, pod.Containers...)
		}
	}
	if len(cs) == 0 {
		t.Fatalf("%s: no container", path)
	}
	return cs, pod
}

// sidecar is the one container of a manifest that runs an image of name.
func sidecar(t *testing.T, path string, cs []container, name string) container {
	t.Helper()
	var found []container
	for _, c := range cs {
		if strings.Contains(c.Image, "/"+name+":") {
			found = append(found, c)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%s: %d containers of %s, want 1", path, len(found), name)
	}
	return found[0]
}

// timeoutOf is the duration of the one --timeout argument of a sidecar;
// false when it has none, or one that is no duration, which it reports.
func timeoutOf(t *testing.T, path string, c container) (time.Duration, bool) {
	t.Helper()
	var flags []string
	for _, a := range c.Args {
		if strings.HasPrefix(strings.TrimLeft(a, "-"), "timeout") {
			flags = append(flags, a)
		}
	}
	if len(flags) != 1 || !strings.HasPrefix(flags[0], "--timeout=") {
		t.Errorf("%s: %s has the timeout arguments %q, want one --timeout=", path, c.Name, flags)
		return 0, false
	}
	d, err := time.ParseDuration(strings.TrimPrefix(flags[0], "--timeout="))
	if err != nil {
		t.Errorf("%s: %s: %v", path, c.Name, err)
		return 0, false
	}
	return d, true
}

// The controller manifests of both builds and of deploy/dev give
// csi-attacher --timeout=60s and csi-provisioner --timeout=150s. The
// provisioner waits longer than the plugin's REST client waits for one
// request: 120 s without idletimeout, and the 120s that the shipped
// configurations set (questions 11, 58 and 95).
func TestSidecarTimeouts(t *testing.T) {
	const restDefault = 120 * time.Second // idletimeout when it is not set
	limits := map[string]time.Duration{"the REST client's default idletimeout": restDefault}
	for _, path := range []string{"cfg/cfg.yaml", "dev/cfg.yaml"} {
		var cfg jcom.JovianDSSCfg
		if err := jcom.SetupConfig(filepath.FromSlash(path), &cfg); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		if cfg.RestEndpointCfg.IdleTimeOut != "120s" {
			t.Errorf("%s: idletimeout %q, want 120s", path, cfg.RestEndpointCfg.IdleTimeOut)
		}
		d, err := time.ParseDuration(cfg.RestEndpointCfg.IdleTimeOut)
		if err != nil {
			t.Errorf("%s: idletimeout: %v", path, err)
		}
		limits["the idletimeout of "+path] = d
	}

	for _, path := range controllerManifests {
		cs, _ := containers(t, path)
		if got, ok := timeoutOf(t, path, sidecar(t, path, cs, "csi-attacher")); ok && got != 60*time.Second {
			t.Errorf("%s: csi-attacher waits %s, want 1m0s", path, got)
		}
		got, ok := timeoutOf(t, path, sidecar(t, path, cs, "csi-provisioner"))
		if !ok {
			continue
		}
		if got != 150*time.Second {
			t.Errorf("%s: csi-provisioner waits %s, want 2m30s", path, got)
		}
		for what, limit := range limits {
			if got <= limit {
				t.Errorf("%s: csi-provisioner waits %s, no longer than %s, %s", path, got, what, limit)
			}
		}
	}
}

// nodeContainer is the container of a node manifest that runs the node
// service of the plugin.
func nodeContainer(t *testing.T, path string) (container, podSpec) {
	t.Helper()
	cs, pod := containers(t, path)
	for _, c := range cs {
		for _, a := range c.Args {
			if a == "--node" {
				return c, pod
			}
		}
	}
	t.Fatalf("%s: no container runs --node", path)
	return container{}, pod
}

// volumeOf is the volume of a pod that a mount names.
func volumeOf(pod podSpec, name string) *volume {
	for i := range pod.Volumes {
		if pod.Volumes[i].Name == name {
			return &pod.Volumes[i]
		}
	}
	return nil
}

// The node container of each node manifest mounts the host's
// /var/lib/kubelet at /var/lib/kubelet, with Bidirectional propagation,
// in place of /var/lib/kubelet/pods: a staging path, under
// /var/lib/kubelet/plugins, is then a mount on the host too, and outlives
// a restart of the container. Nothing else is mounted inside that
// directory, and the container is privileged, which Kubernetes asks of a
// Bidirectional mount (question 32; Testing step 24).
func TestNodeContainerSharesTheKubeletDirectory(t *testing.T) {
	for _, path := range nodeManifests {
		c, pod := nodeContainer(t, path)
		kubelet := 0
		for _, m := range c.VolumeMounts {
			switch {
			case m.MountPath == "/var/lib/kubelet":
				kubelet++
				v := volumeOf(pod, m.Name)
				if m.MountPropagation != "Bidirectional" || v == nil || v.HostPath == nil ||
					v.HostPath.Path != "/var/lib/kubelet" || v.HostPath.Type != "Directory" {
					t.Errorf("%s: the mount of /var/lib/kubelet, propagation %q, volume %+v; want Bidirectional, of the host's /var/lib/kubelet, a Directory",
						path, m.MountPropagation, v)
				}
			case strings.HasPrefix(m.MountPath, "/var/lib/kubelet/"):
				t.Errorf("%s: %s is mounted inside the kubelet's directory", path, m.MountPath)
			}
		}
		if kubelet != 1 {
			t.Errorf("%s: %d mounts of /var/lib/kubelet in %s, want 1", path, kubelet, c.Name)
		}
		if !c.SecurityContext.Privileged {
			t.Errorf("%s: %s is not privileged, and Kubernetes takes a Bidirectional mount only in a privileged container", path, c.Name)
		}
	}
}

// The node manifests of the iSCSI build and of deploy/dev set
// ISCSIADM_HOST_PATH to /usr/local/sbin/iscsiadm, the path on Talos, with
// a comment above it. The node container runs the wrapper's chroot
// strategy, the default, with the host's root at /host, where the wrapper
// finds the host's iscsiadm (questions 33 and 68; Testing step 23).
func TestNodeManifestsGiveTheTalosPathOfIscsiadm(t *testing.T) {
	for _, path := range []string{"joviandss/iscsi/joviandss-csi-node.yaml", "dev/node.yaml"} {
		c, pod := nodeContainer(t, path)
		var values []string
		for _, e := range c.Env {
			switch e.Name {
			case "ISCSIADM_HOST_PATH":
				values = append(values, e.Value)
			case "ISCSIADM_HOST_STRATEGY":
				if e.Value != "chroot" {
					t.Errorf("%s: ISCSIADM_HOST_STRATEGY %q, want the default, chroot", path, e.Value)
				}
			}
		}
		if len(values) != 1 || values[0] != "/usr/local/sbin/iscsiadm" {
			t.Errorf("%s: ISCSIADM_HOST_PATH %q, want /usr/local/sbin/iscsiadm once", path, values)
		}

		raw, err := os.ReadFile(filepath.FromSlash(path))
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(string(raw), "\n")
		for i, l := range lines {
			if strings.TrimSpace(l) == "- name: ISCSIADM_HOST_PATH" &&
				(i == 0 || !strings.HasPrefix(strings.TrimSpace(lines[i-1]), "#")) {
				t.Errorf("%s:%d: ISCSIADM_HOST_PATH has no comment above it", path, i+1)
			}
		}

		host := 0
		for _, m := range c.VolumeMounts {
			if m.MountPath == "/host" {
				if v := volumeOf(pod, m.Name); v != nil && v.HostPath != nil && v.HostPath.Path == "/" {
					host++
				}
			}
		}
		if host != 1 {
			t.Errorf("%s: the host's root is mounted at /host %d times, want once", path, host)
		}
	}
}

// csiMode is the access mode of CSI that the external provisioner and the
// attacher send for an access mode of a claim or a volume, for a driver
// that does not report SINGLE_NODE_MULTI_WRITER, as this plugin does not.
var csiMode = map[string]csi.VolumeCapability_AccessMode_Mode{
	"ReadWriteOnce":    csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER,
	"ReadWriteOncePod": csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER,
	"ReadOnlyMany":     csi.VolumeCapability_AccessMode_MULTI_NODE_READER_ONLY,
	"ReadWriteMany":    csi.VolumeCapability_AccessMode_MULTI_NODE_MULTI_WRITER,
}

// capabilities are the capabilities of CSI that a claim or a volume asks
// for: a mount of its fsType for each of its access modes.
func capabilities(t *testing.T, where string, o object) []*csi.VolumeCapability {
	t.Helper()
	fsType := ""
	if o.Spec.CSI != nil {
		fsType = o.Spec.CSI.FsType
	}
	if len(o.Spec.AccessModes) == 0 {
		t.Errorf("%s: %s %s asks for no access mode", where, o.Kind, o.Metadata.Name)
	}
	var caps []*csi.VolumeCapability
	for _, m := range o.Spec.AccessModes {
		mode, ok := csiMode[m]
		if !ok {
			t.Errorf("%s: %s %s asks for the access mode %q", where, o.Kind, o.Metadata.Name, m)
			continue
		}
		caps = append(caps, &csi.VolumeCapability{
			AccessType: &csi.VolumeCapability_Mount{Mount: &csi.VolumeCapability_MountVolume{FsType: fsType}},
			AccessMode: &csi.VolumeCapability_AccessMode{Mode: mode},
		})
	}
	return caps
}

// The examples of the iSCSI build, in deploy/example and deploy/dev, ask
// for ReadWriteOnce: the nginx claims keep their name,
// joviandss-pvc-rw-many, which their pod names, and every claim and
// volume of the two folders asks for capabilities that the iSCSI build
// takes, so that each is provisioned as shipped. The example of the NFS
// build keeps ReadWriteMany, which the NFS build takes and the iSCSI build
// refuses (question 38; risk 7).
func TestExamplesOfTheISCSIBuildAskForSingleNodeAccess(t *testing.T) {
	saved := jcom.PluginProtocol
	t.Cleanup(func() { jcom.PluginProtocol = saved })

	for _, path := range []string{"example/nginx-pvc.yaml", "dev/nginx-pvc.yaml", "example/nfs/nginx-pvc.yaml"} {
		want := "ReadWriteOnce"
		if strings.Contains(path, "/nfs/") {
			want = "ReadWriteMany"
		}
		claims, used := 0, 0
		for _, o := range objects(t, path) {
			switch o.Kind {
			case "PersistentVolumeClaim":
				claims++
				if o.Metadata.Name != "joviandss-pvc-rw-many" || len(o.Spec.AccessModes) != 1 || o.Spec.AccessModes[0] != want {
					t.Errorf("%s: the claim %s asks for %q, want joviandss-pvc-rw-many asking for %s", path, o.Metadata.Name, o.Spec.AccessModes, want)
				}
			case "Pod":
				for _, v := range o.Spec.Volumes {
					if v.PersistentVolumeClaim != nil && v.PersistentVolumeClaim.ClaimName == "joviandss-pvc-rw-many" {
						used++
					}
				}
			}
		}
		if claims != 1 || used != 1 {
			t.Errorf("%s: %d claims, %d pods' volumes of the claim, want 1 and 1", path, claims, used)
		}
	}

	jcom.PluginProtocol = jcom.ISCSI
	asked := 0
	for _, dir := range []string{"example", "dev"} {
		files, err := filepath.Glob(filepath.Join(dir, "*.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range files {
			for _, o := range objects(t, filepath.ToSlash(path)) {
				if o.Kind != "PersistentVolumeClaim" && o.Kind != "PersistentVolume" {
					continue
				}
				asked++
				if reason := jcom.UnsupportedCapabilities(capabilities(t, path, o)); reason != "" {
					t.Errorf("%s: the iSCSI build refuses %s %s, %q: %s", path, o.Kind, o.Metadata.Name, o.Spec.AccessModes, reason)
				}
			}
		}
	}
	if asked < 7 {
		t.Errorf("%d claims and volumes in deploy/example and deploy/dev, want the 7 there are", asked)
	}

	for _, o := range objects(t, "example/nfs/nginx-pvc.yaml") {
		if o.Kind != "PersistentVolumeClaim" {
			continue
		}
		caps := capabilities(t, "example/nfs/nginx-pvc.yaml", o)
		jcom.PluginProtocol = jcom.NFS
		if reason := jcom.UnsupportedCapabilities(caps); reason != "" {
			t.Errorf("the NFS build refuses the claim of its example: %s", reason)
		}
		jcom.PluginProtocol = jcom.ISCSI
		if jcom.UnsupportedCapabilities(caps) == "" {
			t.Errorf("the iSCSI build takes the claim of the NFS example, %q", o.Spec.AccessModes)
		}
	}
}

// No mapping of a YAML file under deploy/ gives a key twice. A lenient
// parser keeps the last value of such a key and drops the others without
// a word, and a strict one refuses the file. The controller manifests
// gave the plugin's container two securityContext keys, so that one of
// them was never applied.
func TestYAMLGivesNoKeyTwice(t *testing.T) {
	var files []string
	err := filepath.WalkDir(".", func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && (strings.HasSuffix(path, ".yaml") || strings.HasSuffix(path, ".yml")) {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no YAML file under deploy/")
	}
	for _, path := range files {
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		dec := yaml.NewDecoder(f)
		// Strict decoding into an empty interface refuses a key that a
		// mapping gives twice, and reads every other key as it is.
		dec.SetStrict(true)
		for n := 1; ; n++ {
			var doc interface{}
			err := dec.Decode(&doc)
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Errorf("%s, document %d: %v", path, n, err)
				break
			}
		}
		f.Close()
	}
}
