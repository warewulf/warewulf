package check

import (
	"fmt"
	"strings"

	warewulfconf "github.com/warewulf/warewulf/internal/pkg/config"
	"github.com/warewulf/warewulf/internal/pkg/node"
)

// secureSystemCheck reports nodes that cannot fetch the system overlay
// because warewulf:secure includes "system" and they do not boot two-stage
// with dracut, the only boot method that fetches it from a privileged port.
func secureSystemCheck(conf *warewulfconf.WarewulfYaml, nodes []node.Node) []Finding {
	if conf.Warewulf == nil || !conf.Warewulf.SecureSystemOverlay() {
		return nil
	}
	grubBoot := conf.Warewulf.GrubBoot()
	var ids []string
	for _, n := range nodes {
		if twoStage, ok := usesTwoStageBoot(n, grubBoot); ok && !twoStage {
			ids = append(ids, n.Id())
		}
	}
	if len(ids) == 0 {
		return nil
	}
	tag := "IPXEMenuEntry"
	if grubBoot {
		tag = "GrubMenuEntry"
	}
	return []Finding{{
		Severity: Error,
		Message: fmt.Sprintf(`warewulf:secure includes "system", but these nodes do not boot two-stage with dracut and cannot fetch the system overlay; set tag %s=dracut`,
			tag),
		Nodes: ids,
	}}
}

// usesTwoStageBoot reports whether n boots two-stage with dracut, which
// can fetch the system overlay from a privileged port. ok is false when
// n uses a custom iPXE template, whose boot method is unknown.
func usesTwoStageBoot(n node.Node, grubBoot bool) (twoStage bool, ok bool) {
	if grubBoot {
		return n.Tags["GrubMenuEntry"] == "dracut", true
	}
	if n.Ipxe != "" && n.Ipxe != "default" {
		return false, false
	}
	return strings.HasPrefix(n.Tags["IPXEMenuEntry"], "dracut"), true
}
