package config

import (
	"github.com/warewulf/warewulf/internal/pkg/util"
)

// NFSConf represents the NFS configuration that will be used by
// Warewulf to generate exports on the server and mounts on compute
// nodes.
type NFSConf struct {
	EnabledP        *bool            `yaml:"enabled,omitempty" default:"true"`
	ExportsExtended []*NFSExportConf `yaml:"export paths,omitempty" default:"[]"`
	SystemdName     string           `yaml:"systemd name,omitempty" default:"nfsd"`
	// Overlays are the host overlays applied when NFS is configured.
	Overlays OverlayList `yaml:"overlays,omitempty"`
}

func (conf NFSConf) Enabled() bool {
	return util.BoolP(conf.EnabledP)
}

// An NFSExportConf reprents a single NFS export / mount.
type NFSExportConf struct {
	Path          string `yaml:"path" default:"/dev/null"`
	ExportOptions string `yaml:"export options,omitempty" default:"rw,sync,no_subtree_check"`
}
