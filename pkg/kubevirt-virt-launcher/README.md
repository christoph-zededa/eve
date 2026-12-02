# kubevirt-virt-launcher

KubeVirt's `virt-launcher` for eve-k, built from the source of the KubeVirt
version eve-k runs (v1.7.3) on CentOS Stream 10 instead of upstream's CentOS
Stream 9. eve-k needs libvirt 12.1.0 or newer for host USB bus/port matching;
`quay.io/kubevirt/virt-launcher:v1.7.3` ships libvirt 10.10.0.

Nothing runs the image this package builds. It carries the launcher as a
single-layer docker-archive, `/virt-launcher.tar`, and the image reference
inside it, `/virt-launcher.ref`
(`docker.io/lfedge/eve-kubevirt-virt-launcher:v1.7.3-<config digest>`). No
registry has that image, so a node can only run it after importing its own
copy.

## How eve-k uses it

- `pkg/kube/Dockerfile` copies the archive and the reference to `/images/` and
  writes the reference into `VIRT_LAUNCHER_IMAGE` in `kubevirt-operator.yaml`.
- kube-init imports the archive at boot and whenever containerd lacks the image.
- Once KubeVirt is installed, kube-init's monitor sets virt-operator's
  `VIRT_LAUNCHER_IMAGE` to the reference whenever it differs, so nodes
  installed before the launcher changed switch over too.

## Caveat: clusters with mixed EVE releases

`VIRT_LAUNCHER_IMAGE` is cluster-wide, but each node's monitor sets it to the
reference that node's release ships. That breaks a cluster whose nodes run
different EVE releases: during a rolling upgrade, after a node fell back to
its old partition, or when a node with another release joins.

- The first upgraded node points the cluster at its launcher. Nodes that have
  not imported it cannot pull it, so their virt-handler (whose init container
  runs the launcher image) and every VM started or migrated onto them stay in
  `ImagePullBackOff` until they are upgraded too.
- Two releases with different launchers overwrite each other's value on every
  monitor tick (15 s), so virt-operator restarts and KubeVirt keeps re-rolling
  virt-handler and virt-controller until the releases match.

Single-node eve-k is not affected.

A possible fix: point one name per KubeVirt version, such as
`docker.io/lfedge/eve-kubevirt-virt-launcher:v1.7.3`, at each node's own
launcher and let virt-operator only ever name that. Nodes then never disagree,
and an upgraded node uses its new launcher right away. Only a change of that
name, the move off quay's launcher or a KubeVirt version bump, would wait
until every node has it.

## Other caveats

- CentOS Stream 10 builds x86_64 for x86-64-v3, so amd64 nodes and build hosts
  need AVX2. On older CPUs the launcher stops at start with "CPU does not
  support x86-64-v3".
- The monitor sets `VIRT_LAUNCHER_IMAGE` whatever KubeVirt version
  virt-operator runs. After an EVE release that bumps KubeVirt, and this
  launcher with it, the old operator runs the new launcher until
  update-component has upgraded KubeVirt, and keeps doing so if that upgrade
  fails.
- The monitor does not check that its node has imported the image before
  setting it. A failed import, for example on a full `/persist`, points
  virt-operator at an image the node does not have.
- eve-k runs KubeVirt only on amd64, so arm64 kube images carry the launcher
  unused.
