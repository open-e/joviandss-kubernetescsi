# JovianDSS CSI plugin configuration

Plugin configuration goes through config file. Config file itself gets provided to plugin in form of Kubernetes `secret` and has `yaml` format.

Please take notice that name of a file and the name of secret resource is the same as specified in controller config.

```bash
kubectl create secret -n joviandss-csi generic jdss-controller-cfg --from-file ./deploy/cfg/cfg.yaml 
```

If you change config file user have to restart controller service as well.

Here is example config file:

```
loglevel: Info
# logfile: /tmp/csi-log
pool: Pool-0
endpoint:
  addrs:
    - 192.168.0.100
  port: 82
  user: admin
  pass: admin
  idletimeout: 120s
  tries: 3
  retrydelay: 1s
iscsi:
  iqn: iqn.csi.2019-04
  addrs:
    - 192.168.0.100
  port: 3260
```

- `loglevel` the logging level of the plugin. Logging can be done on following levels
    1. Panic
    2. Fatal
    3. Error
    4. Warn
    5. Info
    6. Debug
    7. Trace
- `logfile` user can specify file to output log to, by default log would be printed to standard output.
- `pool` Pool name of the JovianDSS storage that would be used to store volumes, pool have to be created manually on the side of JovianDSS by user. `pool` is a key of the top level of the file, not of the `endpoint` section. The name has at most 12 characters: JovianDSS takes a snapshot only when `<pool>/<volume>@<snapshot>` has at most 255 characters, and the plugin gives a volume a name of up to 128 and a snapshot one of up to 113 ([Volume and snapshot names](volume-and-snapshot-naming.md#what-joviandss-allows-in-a-name)). With a longer name the controller of either build ends at start, with an error that names the pool and the limit, and its pod restarts until the name is corrected.

- `endpoint` is a section of config file instructing controller on how to connect to JovianDSS endpoint using REST API. REST API have to be enabled on the side of JovianDSS storage to make `plugin` work. The plugin uses REST API v4.
    - `addrs` list of addresses of the storage. Only the first address is used to send REST commands; the addresses after it are not used.
    - `port` port that would be used to connect to storage
    - `user` name of the JovianDSS Web/REST user
    - `pass` password of that user
    - `cafile` path of a file with one or more PEM certificates that the plugin trusts beside the certificates of the system: the certificate of the storage itself, or of the CA that signed it. See [Certificate of the storage](#certificate-of-the-storage).
    - `insecure` set it to `true` to turn the check of the storage's certificate off. Not set, the certificate is checked.
    - `prot` is no longer needed: the plugin always uses `https`. Any other value is refused.
    - `idletimeout` time to wait for one REST request to complete before considering it as failed, such as `120s`. `120s` when the key is not set. A volume delete in a pool of a hundred volumes or more can take up to about two minutes, so a value below `120s`, such as `30s`, can fail such a delete. Keep it below the `--timeout` of the provisioner (see [Timeouts of the sidecars](#timeouts-of-the-sidecars)). A value that is not a duration, such as `120` without its unit, makes the setup of the REST client fail: the controller of the iSCSI build then ends at start with an error that names `idletimeout`, and that of the NFS build starts and answers every request to the storage with that error.
    - `tries` how many times a `GET` request that the storage answers without data (status 204) is sent in all: `3` means the first request and two more, `1` means no second request. `3` when the key is not set. No other request is sent again: not a `DELETE` answered 204, which is a success, and not a request that failed.
    - `retrydelay` the pause before such a `GET` is sent again, written like `idletimeout`. `1s` when the key is not set.
    - `maxreplysize` the largest reply of the storage that the plugin reads, in bytes. A larger reply makes its request fail with an error that names the limit. `1048576` (1 MiB) when the key is not set, about five times the largest reply the plugin asks for.
- `iscsi` is a section of config file containing information on how to connect to JovianDSS iscsi targets.
    - `iqn` iqn prefix that would be used for target creation. It may hold lower case letters, digits, `.`, `:` and `-`, has to start and end with a letter or a digit, and may have 155 characters at most: the plugin adds `:` and 64 characters to it, and a target name has 220 at most. `iqn.csi.2019-04` when the key is not set. The node plugin has to know the same prefix: give its flag `--iqnprefix` this value whenever you set the key, or every stage on that node fails (see [Flags of the node plugin](install.md#flags-of-the-node-plugin)). Two configurations of the plugin with the same prefix give the targets of two volumes of the same name one name, so give each configuration a prefix of its own.
    - `addrs` list of addresses that would be used to connect targets
    - `port` iscsi port provided by JovianDSS storage. `3260` when the key is not set.
    - `blocksize` the block size of each volume that the plugin makes without a source, in bytes. `65536` (64 KiB) when the key is not set. JovianDSS takes `4096`, `8192`, `16384`, `32768`, `65536`, `131072`, `262144`, `524288` and `1048576`. Write the number of bytes, such as `65536`. A value such as `64K` fails the read of the configuration file, and a number that JovianDSS does not take fails the setup with an error that names `iscsi.blocksize`; in both cases the controller ends at start. See [Block size and the size of a volume](#block-size-and-the-size-of-a-volume).

Keys that the plugin does not read, such as `name` in the `endpoint` section, are ignored.

## Timeouts of the sidecars

The controller pod runs the plugin beside Kubernetes' sidecars, among them
`csi-provisioner`, which creates and deletes volumes, and `csi-attacher`, which
attaches them to nodes. Each sidecar calls the plugin and gives every call a
time limit, its `--timeout` flag. That flag is an argument of the sidecar's
container in the controller manifest
(`deploy/joviandss/iscsi/joviandss-csi-controller.yaml`, and
`deploy/joviandss/nfs/joviandss-csi-controller.yaml` for NFS), not a key of the
plugin's config file. When the flag is not set, the shipped `csi-attacher`
waits 15 seconds and the shipped `csi-provisioner` 10 seconds.

JovianDSS often needs longer than that:

- **Attaching an iSCSI volume** takes about 25 seconds: about 10 to create its
  target, and about 14 to attach the volume to the target.
- **Deleting a volume** in a pool of a hundred volumes or more can take up to
  about two minutes.

With these defaults, the sidecar would give up while the plugin is still
working, and send the call again later. The volume would be attached or
deleted in the end, but only after a few retries, slower, and with errors such
as a deadline exceeded in the events of the volume.

So the controller manifests shipped with the plugin set a longer `--timeout`:

```yaml
        - name: csi-provisioner
          args:
            - --csi-address=/var/lib/csi/sockets/pluginproxy/csi.sock
            - --volume-name-prefix=pvc-ns
            - --timeout=150s
        - name: csi-attacher
          args:
            - --v=3
            - --csi-address=/var/lib/csi/sockets/pluginproxy/csi.sock
            - --timeout=60s
```

- `--timeout=60s` for `csi-attacher` covers an attach, with room to spare.
- `--timeout=150s` for `csi-provisioner` covers the slowest delete recorded,
  112 seconds.
- The plugin's `idletimeout`, `120s` when it is not set, stays below the
  provisioner's `--timeout`, so that a request the storage does not finish
  fails in the plugin, with its own error, before the provisioner gives up on
  the call. If you change either of them, keep that order.

`idletimeout` bounds each request to the storage alone, so a call that sends
several slow requests can still take longer than its sidecar's `--timeout`;
a publish can pass the attacher's 60 seconds. The sidecar then sends the call
again, and the plugin answers it Aborted while the first call still works on
the same volume. The call succeeds on a later retry.

The manifests leave `csi-snapshotter` at its default, one minute.

## Block size and the size of a volume

Each volume of the iSCSI build is a zvol, a ZFS volume, which stores its data
in blocks of one size, its block size. The plugin sends `iscsi.blocksize`,
64 KiB unless the key says otherwise, with each volume that it makes without
a source, and rounds the size of that volume up to whole blocks of it. Before
the key existed, the plugin sent no block size, and JovianDSS chose its own:
64 KiB on JovianDSS 1 and 16 KiB on JovianDSS 2. A change of the key holds
for the volumes made after it; a volume keeps the block size it was made
with.

- **A volume made from a snapshot or cloned from a volume keeps the block
  size of its source**, whatever the key says. In the iSCSI build it cannot
  be larger than its source either. The controller does not know the file
  system on the source, and the node grows ext4 alone, so CreateVolume
  answers OutOfRange to a claim that asks for more than its source holds,
  also when the claim names ext4.
- **Ask for a size that the block size divides**, such as a size in `Mi` or
  `Gi`. A claim in decimal units, such as `1G` (1,000,000,000 bytes), gets a
  larger volume: 1,000,013,824 bytes, 15,259 blocks of 64 KiB. A snapshot of
  it reports that larger size, which Kubernetes keeps as the snapshot's
  `restoreSize`. The provisioner refuses a claim for a volume made from that
  snapshot that asks for less than `restoreSize`, and the iSCSI build one
  that asks for more than the snapshot holds. So such a claim has to ask for
  the reported size itself, `1000013824`. A claim of `1Gi` gets exactly
  1 GiB, and so does a claim of `1Gi` for a volume made from its snapshot.
- **A small block size reserves more space.** The plugin makes thick volumes:
  each one reserves its whole size on the pool when it is made, and more. The
  block size sets how much more. On one pool of a test appliance, a volume of
  1 GiB reserved 1.95 times its size with blocks of 4 KiB, and 1.065 times
  with blocks of 64 KiB; other pools reserved as little as 1.006 times their
  size at their default block size. The figures depend on the pool, but a
  `blocksize` below 16 KiB can nearly double what a volume reserves, and so
  fill a pool with half as many volumes.

## Certificate of the storage

The plugin talks to the storage over HTTPS only, with TLS 1.2 or newer, and checks the storage's certificate: it has to be signed by a CA the plugin trusts, be within its dates, and list the address given in `addrs`. A storage that still presents the self-signed certificate it was installed with does not pass this check, and every request fails with an error that says `certificate of the appliance not verified`.

There are two ways to make it pass:

1. Import a certificate on the storage that lists the address the plugin connects to, and give the plugin the certificate, or the CA that signed it, with `cafile`. The file has to reach the controller container. Add it to the same `secret` as the config file, under a name of its own:

    ```bash
    kubectl create secret -n joviandss-csi generic jdss-controller-cfg \
        --from-file ./deploy/cfg/cfg.yaml \
        --from-file ca.pem=./storage-ca.pem
    ```

    The controller manifest mounts that `secret` at `/config`, so the file is `/config/ca.pem` in the container:

    ```
    endpoint:
      cafile: /config/ca.pem
    ```

    `cafile` cannot make up for a certificate that is out of its dates or does not list the address in `addrs`.

2. Turn the check off with `insecure: true`. The connection is still encrypted, but the plugin no longer knows that it talks to the storage, so anyone on the network path can read the REST password. Use it only on a network you trust.
