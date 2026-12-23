package proto

import (
	"encoding/json"
	"time"
)

const (
	EnrollPath  = "/api/v1/client/enroll"
	ConnectPath = "/api/v1/client/connect"
)

type MsgType string

const (
	TypeHello     MsgType = "hello"
	TypeHelloAck  MsgType = "hello_ack"
	TypeJob       MsgType = "job"
	TypeResult    MsgType = "result"
	TypeMetrics   MsgType = "metrics"
	TypeInventory MsgType = "inventory"
	TypeError     MsgType = "error"
)

type Envelope struct {
	Type    MsgType         `json:"type"`
	ID      string          `json:"id,omitempty"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

func NewEnvelope(t MsgType, id string, payload any) (Envelope, error) {
	env := Envelope{Type: t, ID: id}
	if payload == nil {
		return env, nil
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return Envelope{}, err
	}
	env.Payload = b
	return env, nil
}

type Hello struct {
	Version   string `json:"version"`
	MachineID string `json:"machine_id"`
	Hostname  string `json:"hostname"`
	OS        string `json:"os"`
	OSVersion string `json:"os_version"`
	Arch      string `json:"arch"`

	Pool string `json:"pool,omitempty"`
	// Role is "host" or "edge"; AdvertiseIP is the uplink's address.
	Role        string `json:"role,omitempty"`
	AdvertiseIP string `json:"advertise_ip,omitempty"`

	Services *ServicesState `json:"services,omitempty"`
}

type ServicesState struct {
	Dpipe    string `json:"dpipe,omitempty"`
	Proxy    string `json:"dproxy,omitempty"`
	Dinit    string `json:"dinit,omitempty"`
	Intproxy string `json:"intproxy,omitempty"`
}

type HelloAck struct {
	ClientID   string    `json:"client_id"`
	ServerTime time.Time `json:"server_time"`
}

type ErrorPayload struct {
	Message string `json:"message"`
}

type JobKind string

const (
	KindVMCreate JobKind = "vm.create"
	KindVMStop    JobKind = "vm.stop"
	KindVMStart   JobKind = "vm.start"
	KindVMDestroy JobKind = "vm.destroy"
	KindVMResize  JobKind = "vm.resize"
	KindVMRestart JobKind = "vm.restart"

	KindSuricataRules JobKind = "suricata.rules"

	KindProxyConfig JobKind = "proxy.config"

	KindIntproxyConfig JobKind = "intproxy.config"

	KindSuricataConfig JobKind = "suricata.config"

	KindDpipeConfig JobKind = "dpipe.config"

	KindVectorConfig JobKind = "vector.config"

	KindCoreDNSConfig JobKind = "coredns.config"

	KindServicesConfig JobKind = "services.config"

	KindCustomCert JobKind = "cert.custom"

	KindCacheReport JobKind = "cache.report"
	KindCachePurge  JobKind = "cache.purge"

	KindHostStatus  JobKind = "host.status"
	KindHostMetrics JobKind = "host.metrics"

	KindDiskPrepare JobKind = "disk.prepare"
	KindDiskSeed    JobKind = "disk.seed"

	KindDiskMove      JobKind = "disk.move"
	KindDiskDropLocal JobKind = "disk.drop_local"

	KindVMExport  JobKind = "vm.export"
	KindVMAttach  JobKind = "vm.attach"
	KindVMRelease JobKind = "vm.release"
	KindVMEvict   JobKind = "vm.evict"
)

type Job struct {
	Kind JobKind `json:"kind"`
	VM   *VMSpec `json:"vm,omitempty"`
	VMID string `json:"vm_id,omitempty"`

	Resize *VMResize `json:"resize,omitempty"`
	Suricata *SuricataRules `json:"suricata,omitempty"`
	Proxy    *ProxyConfig    `json:"proxy,omitempty"`
	Intproxy *IntproxyConfig `json:"intproxy,omitempty"`
	Vector *VectorConfig `json:"vector,omitempty"`
	File *FileConfig `json:"file,omitempty"`
	DpipeCerts *DpipeCerts `json:"dpipe_certs,omitempty"`

	DpipeKeys *DpipeSSHKeys `json:"dpipe_keys,omitempty"`
	Services *ServicesConfig `json:"services,omitempty"`
	CustomCert *CustomCertOrder `json:"custom_cert,omitempty"`
	Cache *CachePurge `json:"cache,omitempty"`
	Seed  *DiskSeed   `json:"seed,omitempty"`
	Move  *DiskMove   `json:"move,omitempty"`

	Record *VMRecord `json:"record,omitempty"`
}

// FSxDisk is an NFS export holding a vm's whole disk as disk.raw.
type FSxDisk struct {
	Server string `json:"server"`
	Path   string `json:"path"`
}

// DiskSeed asks a host to write a rootfs from its cache into an empty volume.
type DiskSeed struct {
	Rootfs string  `json:"rootfs"`
	FSx    FSxDisk `json:"fsx"`
}

// DiskMove asks a host to copy a stopped vm's local disk onto an empty volume
// whose quota is SizeBytes, and boot it from there.
type DiskMove struct {
	FSx       FSxDisk `json:"fsx"`
	SizeBytes int64   `json:"size_bytes"`
}

// VMRecord is what one host knows about a stopped fsx vm that another needs to
// take it over. On an attach Kernel is a URL; IP is only ever reported back.
type VMRecord struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	Boot      string    `json:"boot"`
	CPUs      int       `json:"cpus"`
	MemoryMiB int       `json:"memory_mib"`
	Kernel    string    `json:"kernel,omitempty"`
	Append    string    `json:"append,omitempty"`
	GuestInit bool      `json:"guest_init,omitempty"`
	DiskBytes int64     `json:"disk_bytes,omitempty"`
	FSx       *FSxDisk  `json:"fsx,omitempty"`

	// GuestParams is a disk-boot vm's fw_cfg line, less the host's own key.
	GuestParams string `json:"guest_params,omitempty"`

	Network   bool     `json:"network,omitempty"`
	IP        string   `json:"ip,omitempty"`
	Egress    []string `json:"egress,omitempty"`
	RateMbit  int      `json:"rate_mbit,omitempty"`
	BurstKbit int      `json:"burst_kbit,omitempty"`

	// NFSClient is the reporting host's own address towards the FSx server.
	NFSClient string `json:"nfs_client,omitempty"`
}

// PreparedRootfs names the rootfs a disk.prepare left in the host's cache.
type PreparedRootfs struct {
	Name      string `json:"name"`
	SizeBytes int64  `json:"size_bytes"`
}

// CachePurge names files in the host's image cache to delete. The names are
// bare, relative to the cache directory; the host re-checks what its vms are
// using before removing anything, so a name that has become busy since the
// report is refused rather than acted on.
type CachePurge struct {
	Names []string `json:"names"`
}

// CustomCertOrder asks a host to obtain a certificate for one name over the
// HTTP-01 challenge. The name already points at this host, which is what makes
// the challenge answerable there rather than here.
type CustomCertOrder struct {
	Domain    string `json:"domain"`
	Email     string `json:"email"`
	Directory string `json:"directory"`
}

type ServicesConfig struct {
	Dclient  ServiceRelease `json:"dclient"`
	Dpipe    ServiceRelease `json:"dpipe"`
	Proxy    ServiceRelease `json:"dproxy"`
	Intproxy ServiceRelease `json:"intproxy"`

	// Dinit is not a service: it is the guest init dclient copies into every
	// rootfs it builds from a container tar. It is delivered the same way.
	Dinit ServiceRelease `json:"dinit"`

	Force bool `json:"force,omitempty"`
}

type ServiceRelease struct {
	Version string `json:"version,omitempty"`

	DownloadURL string `json:"download_url,omitempty"`
}

type FileConfig struct {
	Config string `json:"config"`
}

// IntproxyConfig carries the config and the fleet wildcard certificate. The
// certificate is the same one dpipe serves; intproxy gets its own copy so the
// two services stay independently installable.
type IntproxyConfig struct {
	Config string `json:"config"`
	Cert   string `json:"cert,omitempty"`
	Key    string `json:"key,omitempty"`
}

// IntegrationTokenRequest is what dclient relays to the control server on
// intproxy's behalf. The vm is named by address; the control server matches it
// against the vms it knows belong to the calling host.
type IntegrationTokenRequest struct {
	VMIP        string `json:"vm_ip"`
	Integration string `json:"integration"`
	Repo        string `json:"repo,omitempty"`
	// Resource is the integration-defined scope; llm puts
	// "<provider>[@global]/<openai|anthropic|responses>" here.
	Resource string `json:"resource,omitempty"`
	Write    bool   `json:"write"`
}

type IntegrationTokenResponse struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
	Account   string    `json:"account,omitempty"`
	// Upstream is the https base the token belongs to, when the integration
	// has more than one.
	Upstream string `json:"upstream,omitempty"`
	// Meter asks intproxy to record usage under it: "<user>/<vm>/<provider>".
	Meter string `json:"meter,omitempty"`

	// Set for a user proxy: the headers to add, the methods allowed, and
	// whether its upstream's certificate goes unchecked.
	Headers     map[string]string `json:"headers,omitempty"`
	Methods     []string          `json:"methods,omitempty"`
	InsecureTLS bool              `json:"insecure_tls,omitempty"`
}

const IntegrationTokenPath = "/api/v1/client/integration/token"

// LLMModelsRequest asks which models a vm can reach through intproxy.
type LLMModelsRequest struct {
	VMIP string `json:"vm_ip"`
}

const LLMModelsPath = "/api/v1/client/llm/models"

// InfoRequest is one request a vm made to info.int.<tld>, relayed as it came.
type InfoRequest struct {
	VMIP   string          `json:"vm_ip"`
	Method string          `json:"method"`
	Path   string          `json:"path"`
	Query  string          `json:"query,omitempty"`
	Body   json.RawMessage `json:"body,omitempty"`
}

const InfoPath = "/api/v1/client/info"

type DpipeCerts struct {
	Cert string `json:"cert"`
	Key  string `json:"key"`
	Fingerprint string `json:"fingerprint,omitempty"`

	// Named certificates, one per custom domain, selected by SNI. The pair
	// above stays the fallback for everything under the fleet's own domain.
	Named []DpipeNamedCert `json:"named,omitempty"`
}

// DpipeSSHKeys carries the fleet's ssh identities, issued once by the control
// server and the same on every host. Hosts do not generate their own: a
// rebuilt host would then present a new host key and every user's client
// would report that the identity changed.
type DpipeSSHKeys struct {
	// HostKey is what the user's client pins; ClientKey is what a guest's
	// authorized_keys holds. Both are OpenSSH private keys in PEM form, each
	// with its authorized_keys line beside it.
	HostKey   string `json:"host_key"`
	HostPub   string `json:"host_pub"`
	ClientKey string `json:"client_key"`
	ClientPub string `json:"client_pub"`
	// KnownHosts is only sent to an edge, to pin the hosts it logs in to.
	KnownHosts string `json:"known_hosts,omitempty"`
}

type DpipeNamedCert struct {
	SNI  string `json:"sni"`
	Cert string `json:"cert"`
	Key  string `json:"key"`
}

type VectorConfig struct {
	Version string `json:"version"`

	Config string `json:"config,omitempty"`
}

type SuricataRules struct {
	Rules string `json:"rules"`

	// Resolver is the host:port dclient looks up placeholder names against.
	Resolver string `json:"resolver,omitempty"`
}

// A rule address written as ResolvePrefix + name + ResolveSuffix is replaced by
// dclient with the name's current A records.
const (
	ResolvePrefix = "@resolve:"
	ResolveSuffix = "@"
)

type ProxyConfig struct {
	Config string `json:"config"`
	CookieSecret     string `json:"cookie_secret,omitempty"`
	CookieSecretPath string `json:"cookie_secret_path,omitempty"`

	SiteHTML string `json:"site_html,omitempty"`
	SitePath string `json:"site_path,omitempty"`
}

type VMSpec struct {
	Name string `json:"name,omitempty"`
	Boot string `json:"boot,omitempty"`

	Kernel       string `json:"kernel,omitempty"`
	KernelSHA    string `json:"kernel_sha256,omitempty"`
	Initrd       string `json:"initrd,omitempty"`
	InitrdSHA    string `json:"initrd_sha256,omitempty"`
	Rootfs       string `json:"rootfs,omitempty"`
	RootfsSHA    string `json:"rootfs_sha256,omitempty"`
	RootfsTar    string `json:"rootfs_tar,omitempty"`
	RootfsTarSHA string `json:"rootfs_tar_sha256,omitempty"`
	RootfsSize   string `json:"rootfs_size,omitempty"`
	Disk         string `json:"disk,omitempty"`
	DiskSHA      string `json:"disk_sha256,omitempty"`
	DiskSize     string `json:"disk_size,omitempty"`
	Append       string `json:"append,omitempty"`
	Firmware     string `json:"firmware,omitempty"`

	CPUs   int `json:"cpus,omitempty"`
	Memory int `json:"memory_mib,omitempty"`

	NoNetwork bool     `json:"no_network,omitempty"`
	IP        string   `json:"ip,omitempty"`
	Egress    []string `json:"egress,omitempty"`
	EgressAny bool     `json:"egress_any,omitempty"`
	RateMbit  int      `json:"rate_mbit,omitempty"`
	BurstKbit int      `json:"burst_kbit,omitempty"`

	Image *ImageConfig `json:"image,omitempty"`

	Git *GitIdentity `json:"git,omitempty"`

	// InitScript runs once as root on the first boot. Only a guest booted by
	// dinit runs it.
	InitScript string `json:"init_script,omitempty"`

	FSx *FSxDisk `json:"fsx,omitempty"`
}

// GitIdentity is the creator's git user.name and user.email, set globally in the
// guest on its first boot. Only a guest booted by dinit applies it.
type GitIdentity struct {
	Name  string `json:"name,omitempty"`
	Email string `json:"email,omitempty"`
}

// VMResize is the new size of a vm that already exists. The host records it and
// the guest picks it up on its next boot, so nothing here touches a running
// qemu. DiskSize may only grow: the host refuses anything smaller than the disk
// it already has. Kernel, when set, is fetched and swapped in for the next boot.
type VMResize struct {
	CPUs     int    `json:"cpus"`
	Memory   int    `json:"memory_mib"`
	DiskSize string `json:"disk_size,omitempty"`

	Kernel    string `json:"kernel,omitempty"`
	KernelSHA string `json:"kernel_sha256,omitempty"`
}

// ImageConfig is what the container image declared, carried from the os image
// row to the guest: `docker export` keeps none of it, so a rootfs tar alone
// cannot tell dinit who to run the workload as or what to run.
type ImageConfig struct {
	User       string   `json:"user,omitempty"`
	Entrypoint []string `json:"entrypoint,omitempty"`
	Cmd        []string `json:"cmd,omitempty"`
	Env        []string `json:"env,omitempty"`
}

type JobResult struct {
	Kind  JobKind `json:"kind"`
	OK    bool    `json:"ok"`
	Error string  `json:"error,omitempty"`
	VM    *VMInfo `json:"vm,omitempty"`
	Services *ServicesState `json:"services,omitempty"`

	Domain string `json:"domain,omitempty"`
	Cert   *IssuedCert `json:"cert,omitempty"`
	Cache  *CachePurgeResult `json:"cache,omitempty"`
	Rootfs *PreparedRootfs   `json:"rootfs,omitempty"`

	// Record answers vm.export and vm.attach; an export of a vm the host does
	// not have is OK with no record.
	Record *VMRecord `json:"record,omitempty"`

	Status  []ComponentStatus `json:"status,omitempty"`
	Metrics *Metrics          `json:"metrics,omitempty"`
}

// ComponentStatus is one host service as dclient saw it when asked.
type ComponentStatus struct {
	Name    string `json:"name"`
	State   string `json:"state"`
	Detail  string `json:"detail"`
	Version string `json:"version,omitempty"`
}

// CachePurgeResult answers both cache job kinds. Entries is what the cache
// holds once the job is done, so a purge hands back the new state and the
// caller never has to ask twice; a report is a purge of nothing.
type CachePurgeResult struct {
	Entries    []CacheEntry   `json:"entries"`
	Removed    []string       `json:"removed,omitempty"`
	FreedBytes int64          `json:"freed_bytes"`
	Refused    []CacheRefusal `json:"refused,omitempty"`
}

type CacheRefusal struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

type IssuedCert struct {
	Cert string `json:"cert"`
	Key  string `json:"key"`
}

type VMInfo struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Boot      string `json:"boot"`
	CPUs      int    `json:"cpus"`
	MemoryMiB int    `json:"memory_mib"`
	IP        string `json:"ip,omitempty"`
}

type Inventory struct {
	VMs []VMState `json:"vms"`
}

type CacheKind string

const (
	// CacheRootfs is an ext4 built from a tar. Every vm created from it overlays
	// it as a qcow2 backing file, so one that is in use cannot be removed
	// without breaking those vms.
	CacheRootfs CacheKind = "rootfs"
	// CacheTar is a downloaded rootfs tar: only an input to the ext4 build, and
	// dead weight once that has happened.
	CacheTar CacheKind = "tar"
	// CacheDownload is any other downloaded artifact -- a kernel, an initrd, a
	// prebuilt filesystem image.
	CacheDownload CacheKind = "download"
)

type CacheEntry struct {
	Name       string    `json:"name"`
	Kind       CacheKind `json:"kind"`
	SizeBytes  int64     `json:"size_bytes"`
	ModifiedAt time.Time `json:"modified_at"`
	// InUseBy lists the ids of vms on this host booting from this file. Empty
	// means no vm references it, which is what makes it safe to remove.
	InUseBy []string `json:"in_use_by,omitempty"`
}

type VMState struct {
	VMInfo
	Running   bool      `json:"running"`
	CreatedAt time.Time `json:"created_at"`

	// Record lets control hand an fsx vm to another host while this one is offline.
	Record *VMRecord `json:"record,omitempty"`
}

type Metrics struct {
	CPUCount       int     `json:"cpu_count"`
	CPUPercent     float64 `json:"cpu_percent"`
	Load1          float64 `json:"load1"`
	Load5          float64 `json:"load5"`
	Load15         float64 `json:"load15"`
	MemTotalBytes  int64   `json:"mem_total_bytes"`
	MemUsedBytes   int64   `json:"mem_used_bytes"`
	DiskTotalBytes int64   `json:"disk_total_bytes"`
	DiskUsedBytes  int64   `json:"disk_used_bytes"`
	UptimeSeconds  int64   `json:"uptime_seconds"`
}

type EnrollRequest struct {
	Key       string `json:"key"`
	MachineID string `json:"machine_id"`
	Hostname  string `json:"hostname"`
	OS        string `json:"os"`
	OSVersion string `json:"os_version"`
	Arch      string `json:"arch"`
	Version   string `json:"version"`
}

type EnrollResponse struct {
	ClientID string `json:"client_id"`
	Token    string `json:"token"`
}
