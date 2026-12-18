package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"control/internal/db"
)

const (
	settingClientOpenEnrollment = "client_open_enrollment"

	settingSignupsEnabled = "signups_enabled"

	settingUpdateCheckEnabled = "update_check_enabled"

	settingDclientDownloadURL = "dclient_download_url"
	settingDpipeDownloadURL   = "dpipe_download_url"
	settingProxyDownloadURL   = "dproxy_download_url"
	settingDinitDownloadURL   = "dinit_download_url"

	settingIntproxyDownloadURL = "intproxy_download_url"

	settingVectorVersion      = "vector_version"
	settingClickHouseURL      = "clickhouse_url"
	settingClickHouseUser     = "clickhouse_user"
	settingClickHousePassword = "clickhouse_password"

	settingResolverUpstream = "resolver_upstream"

	settingReservedVMNames = "reserved_vm_names"

	settingAuditRetentionDays = "audit_log_retention_days"

	settingVMAllowEverything = "vm_allow_everything_enabled"
	settingUserDockerImages  = "user_docker_images_enabled"

	settingVMMaxUploadMiB = "vm_max_upload_mib"

	settingDiskLocalEnabled  = "vm_disk_local_enabled"
	settingDiskFSxEnabled    = "vm_disk_fsx_enabled"
	settingFSxFileSystemID   = "fsx_file_system_id"
	settingFSxRegion         = "fsx_region"
	settingFSxParentVolumeID = "fsx_parent_volume_id"
	settingFSxNFSClients     = "fsx_nfs_clients"
)

type settingKind string

const (
	settingBool   settingKind = "bool"
	settingString settingKind = "string"
	settingSecret settingKind = "secret"
)

type settingDef struct {
	Key         string      `json:"key"`
	Kind        settingKind `json:"kind"`
	Label       string      `json:"label"`
	Description string      `json:"description"`
	Placeholder string `json:"placeholder,omitempty"`
	Warn    bool   `json:"warn"`
	Default string `json:"-"`
	validate func(string) error `json:"-"`
}

var settingDefs = []settingDef{
	{
		Key:   settingSignupsEnabled,
		Kind:  settingBool,
		Label: "Email and password sign-ups",
		Description: "Let anyone create an account with an email and a password from the " +
			"sign-up page. With this off the form says so and the endpoint refuses. This " +
			"governs that form only -- each sign-in provider below decides separately " +
			"whether it may create accounts.",
		Default: "true",
	},
	{
		Key:   settingUpdateCheckEnabled,
		Kind:  settingBool,
		Label: "Check for updates",
		Description: "Ask releases.dummie.dev once an hour whether a newer version is out, " +
			"sending only this server's version, and show release notes under What's new in " +
			"the sidebar. With this off nothing is sent and the button is hidden.",
		Default: "true",
	},
	{
		Key:   settingClientOpenEnrollment,
		Kind:  settingBool,
		Label: "Open client enrollment",
		Description: "Let a machine enroll itself with no enrollment key. " +
			"Anything that can reach the enrollment endpoint can then join the fleet, " +
			"so leave this off unless the control plane is on a network you own.",
		Warn:    true,
		Default: "false",
	},
	{
		Key:   settingVMAllowEverything,
		Kind:  settingBool,
		Label: "Let users allow everything",
		Description: "Show the \"Allow everything\" button on a VM's allowed destinations, which " +
			"takes the VM off the egress allowlist for a while. With this off the button is hidden " +
			"and the API refuses that entry; ones already recorded stay until they expire.",
		Warn:    true,
		Default: "false",
	},
	{
		Key:   settingUserDockerImages,
		Kind:  settingBool,
		Label: "Let users add Docker images",
		Description: "Let users build an OS image from a public Docker image when creating a VM. " +
			"Every image they add joins the catalogue for everyone. With this off only admins " +
			"can add OS images.",
		Default: "false",
	},
	{
		Key:   settingVMMaxUploadMiB,
		Kind:  settingString,
		Label: "VM upload limit (MiB)",
		Description: "The largest file a user can upload into a VM from the agent page's transfer " +
			"tab. Checked in the browser, so it guards the relay rather than the VM: the user " +
			"already has a shell in there.",
		Placeholder: "100",
		Default:     "100",
		validate:    validateMaxUploadMiB,
	},
	{
		Key:   settingDclientDownloadURL,
		Kind:  settingString,
		Label: "dclient download URL",
		Description: "Where hosts fetch dclient from, unless the host's own page names something " +
			"else. Empty means the published release for this control server's version, which is " +
			"what a normal installation wants -- set this to run builds that were never released, " +
			"such as from a local artifact server. Either the binary itself or a .tar.gz holding " +
			"it, decided by the suffix. Nothing is upgraded by saving this: it is the source a " +
			"host uses when it installs, and installing is per host.",
		Placeholder: "http://10.68.0.1:8081/backstage/dclient/dclient",
		validate:    validateServiceDownloadURL,
	},
	{
		Key:         settingDpipeDownloadURL,
		Kind:        settingString,
		Label:       "dpipe download URL",
		Description: "The same, for dpipe.",
		Placeholder: "http://10.68.0.1:8081/backstage/dpipe/dpipe",
		validate:    validateServiceDownloadURL,
	},
	{
		Key:         settingProxyDownloadURL,
		Kind:        settingString,
		Label:       "dproxy download URL",
		Description: "The same, for dproxy.",
		Placeholder: "http://10.68.0.1:8081/backstage/dproxy/dproxy",
		validate:    validateServiceDownloadURL,
	},
	{
		Key:         settingIntproxyDownloadURL,
		Kind:        settingString,
		Label:       "intproxy download URL",
		Description: "The same, for intproxy -- the integration proxy each host serves at " +
			"github.int.<tld>, so a VM can clone a private repository without holding a " +
			"credential of its own.",
		Placeholder: "http://10.68.0.1:8081/backstage/intproxy/intproxy",
		validate:    validateServiceDownloadURL,
	},
	{
		Key:         settingDinitDownloadURL,
		Kind:        settingString,
		Label:       "dinit download URL",
		Description: "The same, for dinit -- the guest init each host copies into the rootfs " +
			"it builds from an OS image tar, so that an image needs no init, dhcp client or sshd " +
			"of its own. A host installs it on its next connect; images already built are rebuilt " +
			"the next time a VM is created from them.",
		Placeholder: "http://10.68.0.1:8081/backstage/dinit/dinit",
		validate:    validateServiceDownloadURL,
	},
	{
		Key:   settingVectorVersion,
		Kind:  settingString,
		Label: "Vector version",
		Description: "The vector release each client downloads and runs to ship suricata's " +
			"events to clickhouse. Changing it re-installs vector on every host on its next " +
			"connect, so move it deliberately.",
		Placeholder: "0.57.0",
		Default:     "0.57.0",
		validate:    validateVectorVersion,
	},
	{
		Key:   settingClickHouseURL,
		Kind:  settingString,
		Label: "ClickHouse URL",
		Description: "The HTTP endpoint vector on each host ships events to. Not this server's " +
			"own clickhouse connection, which is CLICKHOUSE_URL in the environment and is usually " +
			"a different address and protocol -- this one has to be reachable from every qemu host, " +
			"not just from the control server. Empty stops vector from being installed at all.",
		Placeholder: "http://10.68.0.1:8123",
		validate:    validateClickHouseURL,
	},
	{
		Key:         settingClickHouseUser,
		Kind:        settingString,
		Label:       "ClickHouse user",
		Description: "The account clients authenticate to clickhouse as.",
		Placeholder: "dummie",
		Default:     "dummie",
	},
	{
		Key:   settingClickHousePassword,
		Kind:  settingSecret,
		Label: "ClickHouse password",
		Description: "Written to /etc/vector/vector.yaml on every host, so it is only as " +
			"private as the least private machine in the fleet. Never shown again once saved.",
	},
	{
		Key:   settingResolverUpstream,
		Kind:  settingString,
		Label: "Resolver upstream",
		Description: "Where the resolver on each qemu host forwards the lookups it is willing " +
			"to answer. Guests never reach it themselves -- they only ever talk to their own " +
			"gateway -- so this is the one place a fleet decides who sees its dns.",
		Placeholder: "1.1.1.1",
		Default:     "1.1.1.1",
		validate:    validateResolverUpstream,
	},
	{
		Key:   settingReservedVMNames,
		Kind:  settingString,
		Label: "Disallowed VM names",
		Description: "Further names nobody may give a VM, comma separated. A VM's name is the " +
			"host its http route is published under, so a name that collides with one of the " +
			"control plane's own hostnames would shadow it for the whole fleet -- which is why " +
			"www, console, shell and int are always refused and are not listed here. Existing " +
			"VMs keep the names they already have.",
		Placeholder: "status, api",
		validate:    validateReservedVMNames,
	},
	{
		Key:   settingAuditRetentionDays,
		Kind:  settingString,
		Label: "Audit log retention (days)",
		Description: "How long entries in the audit log are kept. A daily sweep deletes " +
			"anything older, so shortening this drops history for good on its next run.",
		Placeholder: "30",
		Default:     "30",
		validate:    validateAuditRetentionDays,
	},
	{
		Key:   settingDiskLocalEnabled,
		Kind:  settingBool,
		Label: "Local VM disks",
		Description: "Let users create VMs whose disk is a qcow2 file on the host. VMs that " +
			"already have one keep it when this is turned off.",
		Default: "true",
	},
	{
		Key:   settingDiskFSxEnabled,
		Kind:  settingBool,
		Label: "FSx for OpenZFS VM disks",
		Description: "Let users create VMs whose whole disk is its own FSx for OpenZFS volume, " +
			"cloned from a snapshot of its OS image. Needs the file system below, an IAM role " +
			"for this server that may manage its volumes and snapshots, and nfs-common on every host.",
		Default: "false",
	},
	{
		Key:   settingFSxFileSystemID,
		Kind:  settingString,
		Label: "FSx file system ID",
		Description: "The FSx for OpenZFS file system VM disks are created on. Use a " +
			"SINGLE_AZ_HA_2 deployment in the hosts' region so a file server failure does not take the disks with it.",
		Placeholder: "fs-0123456789abcdef0",
		validate:    validatePattern(fsxFileSystemIDPattern, "must look like fs-0123456789abcdef0"),
	},
	{
		Key:         settingFSxRegion,
		Kind:        settingString,
		Label:       "FSx region",
		Description: "The AWS region of the file system. Empty uses the region of this server's AWS configuration.",
		Placeholder: "ap-south-1",
		validate:    validatePattern(awsRegionPattern, "must be a region like ap-south-1"),
	},
	{
		Key:   settingFSxParentVolumeID,
		Kind:  settingString,
		Label: "FSx parent volume ID",
		Description: "The volume every VM and image volume is created under. Empty uses the " +
			"file system's root volume.",
		Placeholder: "fsvol-0123456789abcdef0",
		validate:    validatePattern(fsxVolumeIDPattern, "must look like fsvol-0123456789abcdef0"),
	},
	{
		Key:   settingFSxNFSClients,
		Kind:  settingString,
		Label: "FSx NFS clients",
		Description: "The CIDR every disk volume is exported to: the hosts' subnet, and nothing " +
			"wider. Hosts mount as root, so the export does not squash root.",
		Placeholder: "10.0.1.0/24",
		Warn:        true,
		validate:    validateFSxClients,
	},
}

var (
	fsxFileSystemIDPattern = regexp.MustCompile(`^fs-[0-9a-f]{8,17}$`)
	fsxVolumeIDPattern     = regexp.MustCompile(`^fsvol-[0-9a-f]{8,17}$`)
	awsRegionPattern       = regexp.MustCompile(`^[a-z]{2}(-[a-z]+)+-\d$`)
)

func validatePattern(re *regexp.Regexp, msg string) func(string) error {
	return func(v string) error {
		if v = strings.TrimSpace(v); v != "" && !re.MatchString(v) {
			return errors.New(msg)
		}
		return nil
	}
}

func validateFSxClients(v string) error {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil
	}
	_, n, err := net.ParseCIDR(v)
	if err != nil {
		return errors.New("must be a CIDR like 10.0.1.0/24")
	}
	if ones, _ := n.Mask.Size(); ones < 8 {
		return errors.New("that is wider than any hosts' subnet should be; name the subnet the hosts are in")
	}
	return nil
}

func validateMaxUploadMiB(v string) error {
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || n < 1 || n > 1024 {
		return errors.New("enter a whole number of MiB between 1 and 1024")
	}
	return nil
}

func validateAuditRetentionDays(v string) error {
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || n < 1 || n > 3650 {
		return errors.New("enter a whole number of days between 1 and 3650")
	}
	return nil
}

func validateReservedVMNames(v string) error {
	for _, name := range parseReservedVMNames(v) {
		if !vmNamePattern.MatchString(name) {
			return fmt.Errorf("%q is not a name anyone could request: use lowercase letters, digits and single hyphens", name)
		}
	}
	return nil
}

func parseReservedVMNames(v string) []string {
	var out []string
	for _, part := range strings.Split(v, ",") {
		if name := strings.ToLower(strings.TrimSpace(part)); name != "" {
			out = append(out, name)
		}
	}
	return out
}

func validateResolverUpstream(v string) error {
	if v == "" {
		return errors.New("a resolver upstream is required; guests cannot resolve anything without one")
	}
	host := v
	if h, _, err := net.SplitHostPort(v); err == nil {
		host = h
	}
	if net.ParseIP(host) == nil {
		return errors.New("must be an IP address, optionally with a port like 10.0.0.1:5353")
	}
	return nil
}

func validateVectorVersion(v string) error {
	if !releaseVersionRe.MatchString(v) {
		return errors.New("must be a release number like 0.57.0")
	}
	return nil
}

func validateClickHouseURL(v string) error {
	if v == "" {
		return nil
	}
	u, err := url.Parse(v)
	if err != nil {
		return errors.New("must be a valid URL")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return errors.New("must be an http or https URL")
	}
	if u.Host == "" {
		return errors.New("must include a host, e.g. http://10.0.0.1:8123")
	}
	return nil
}

func settingDefByKey(key string) (settingDef, bool) {
	for _, d := range settingDefs {
		if d.Key == key {
			return d, true
		}
	}
	return settingDef{}, false
}

func parseSettingBool(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

func formatSettingBool(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

func setting(ctx context.Context, q *db.Queries, key string) string {
	def, ok := settingDefByKey(key)
	if !ok {
		return ""
	}
	row, err := q.GetSetting(ctx, key)
	if err != nil {
		return def.Default
	}
	return row.Value
}

func boolSetting(ctx context.Context, q *db.Queries, key string) bool {
	return parseSettingBool(setting(ctx, q, key))
}

func intSetting(ctx context.Context, q *db.Queries, key string) int {
	if n, err := strconv.Atoi(strings.TrimSpace(setting(ctx, q, key))); err == nil {
		return n
	}
	def, _ := settingDefByKey(key)
	n, _ := strconv.Atoi(def.Default)
	return n
}
