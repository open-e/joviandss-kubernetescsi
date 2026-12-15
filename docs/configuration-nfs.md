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
nfs:
  addrs:
    - 192.168.0.100
```

Read about top level configuration options, `pool` among them, and `endpoint` section in [configuration guide](configuration.md). The name in `pool` has at most 12 characters: with a longer one the controller ends at start, with an error that names the pool and the limit. `idletimeout` is `120s` when the key is not set. The same guide explains the [timeouts of the sidecars](configuration.md#timeouts-of-the-sidecars), which apply to the NFS build too.

The NFS build has no `blocksize`: it rounds the size of a volume up to whole blocks of 64 KiB. Ask for a size that 64 KiB divides, such as a size in `Mi` or `Gi`. A claim in decimal units, such as `1G` (1,000,000,000 bytes), reserves more than it asks for, 1,000,013,824 bytes. A volume made from a snapshot or cloned from a volume can be larger than its source: the NFS build grows it to the size of its claim.

- `nfs` is a section of config file containing information on how to connect to JovianDSS nfs resources.
    - `addrs` list of addresses that would be used to connect shares
