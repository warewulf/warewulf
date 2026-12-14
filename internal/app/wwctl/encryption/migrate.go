package encryption

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/warewulf/warewulf/internal/pkg/config"
	"github.com/warewulf/warewulf/internal/pkg/node"
	"github.com/warewulf/warewulf/internal/pkg/wwenc"
	"github.com/warewulf/warewulf/internal/pkg/wwlog"
)

// MigrateOptions configures the node and profile migration commands.
type MigrateOptions struct {
	InputPath      string
	OutputPath     string
	PasswordFile   string
	FieldWithLabel []string
	Prompt         func(label string, confirm bool) (string, error)
	ErrOut         io.Writer
}

// MigrateNodes encrypts the selected fields of every node in the input
// nodes.conf.
func MigrateNodes(opts MigrateOptions) error {
	return migrate(opts, "node", func(reg *node.NodesYaml) []migrationTarget {
		names := slices.Sorted(maps.Keys(reg.Nodes))
		targets := make([]migrationTarget, 0, len(names))
		for _, name := range names {
			if n := reg.Nodes[name]; n != nil {
				targets = append(targets, migrationTarget{name: name, profile: &n.Profile})
			}
		}
		return targets
	})
}

// MigrateProfiles encrypts the selected fields of every profile.
func MigrateProfiles(opts MigrateOptions) error {
	return migrate(opts, "profile", func(reg *node.NodesYaml) []migrationTarget {
		names := slices.Sorted(maps.Keys(reg.NodeProfiles))
		targets := make([]migrationTarget, 0, len(names))
		for _, name := range names {
			if p := reg.NodeProfiles[name]; p != nil {
				targets = append(targets, migrationTarget{name: name, profile: p})
			}
		}
		return targets
	})
}

type migrationTarget struct {
	name    string
	profile *node.Profile
}

func migrate(opts MigrateOptions, kind string, targetsFor func(*node.NodesYaml) []migrationTarget) error {
	if len(opts.FieldWithLabel) == 0 {
		return fmt.Errorf("at least one field-with-label is required")
	}
	selectors, labels, err := parseFieldSelectors(opts.FieldWithLabel)
	if err != nil {
		return err
	}

	inputPath := opts.InputPath
	outputPath := opts.OutputPath
	if inputPath == "" {
		inputPath = config.Get().Paths.NodesConf()
	}
	if outputPath == "" {
		outputPath = config.Get().Paths.NodesConf()
	}
	if outputPath == "-" {
		return fmt.Errorf("--output-path must be a file path, not -")
	}

	data, err := os.ReadFile(inputPath)
	if err != nil {
		return err
	}
	registry, err := node.Parse(data)
	if err != nil {
		return fmt.Errorf("parsing %s: %w", inputPath, err)
	}

	targets := targetsFor(&registry)

	type pendingValue struct {
		target   migrationTarget
		selector fieldSelector
		value    string
	}
	var pending []pendingValue

	for _, selector := range selectors {
		matches := 0
		for _, target := range targets {
			value, found, err := selector.lookup(target.profile)
			if errors.Is(err, errNotString) {
				return fmt.Errorf("%s %q field %q: %w; encrypt it with wwctl %s edit",
					kind, target.name, selector.field, err, kind)
			} else if err != nil {
				return fmt.Errorf("%s %q field %q: %w", kind, target.name, selector.field, err)
			}
			if !found {
				continue
			}
			matches++
			switch {
			case value == "":
				wwlog.Warn("%s %q field %q is empty, skipping", kind, target.name, selector.field)
			case wwenc.HasCiphertextPrefix(value):
				if err := wwenc.ValidateCiphertext(value); err != nil {
					return fmt.Errorf("%s %q field %q: %w",
						kind, target.name, selector.field, err)
				}
				wwlog.Warn("%s %q field %q is already encrypted, skipping", kind, target.name, selector.field)
			default:
				pending = append(pending, pendingValue{target: target, selector: selector, value: value})
			}
		}
		if matches == 0 {
			if kind == "node" {
				return fmt.Errorf("no node sets field %q; a value inherited from a profile "+
					"is encrypted with \"wwctl profile encrypt\"", selector.field)
			}
			return fmt.Errorf("no profile sets field %q", selector.field)
		}
	}

	if len(pending) == 0 {
		wwlog.Info("No values to encrypt.")
		return nil
	}

	passwords, err := loadOrPromptPasswords(opts, labels)
	if err != nil {
		return err
	}

	for _, item := range pending {
		ciphertext, err := wwenc.Encrypt(item.selector.label, item.value, passwords)
		if err != nil {
			return fmt.Errorf("encrypting %s %q field %q: %w",
				kind, item.target.name, item.selector.field, err)
		}
		item.selector.set(item.target.profile, ciphertext)
	}

	if err := writeBackup(outputPath); err != nil {
		return err
	}
	if err := registry.PersistToFile(outputPath); err != nil {
		return err
	}

	wwlog.Info("Encrypted %d value(s).", len(pending))
	return nil
}

// loadOrPromptPasswords resolves the password source like wwctl encrypt. A
// configured source wins; the prompt is used only when none is configured.
func loadOrPromptPasswords(opts MigrateOptions, labels []string) (map[string]string, error) {
	passwords, source, err := LoadPasswords(opts.PasswordFile)
	switch {
	case errors.Is(err, wwenc.ErrNoPasswordSource):
		if opts.Prompt == nil {
			return nil, err
		}
		passwords = make(map[string]string, len(labels))
		for _, label := range labels {
			password, promptErr := opts.Prompt(label, true)
			if promptErr != nil {
				return nil, promptErr
			}
			passwords[label] = password
		}
	case err != nil:
		return nil, err
	default:
		out := opts.ErrOut
		if out == nil {
			out = os.Stderr
		}
		for _, label := range labels {
			ReportSource(out, label, source)
		}
	}
	return passwords, nil
}

// writeBackup copies path to path+"-old" with mode 0600, because the file
// still contains plaintext. The first backup is kept: it holds the plaintext
// state before the migration started.
func writeBackup(path string) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}

	backupPath := path + "-old"
	file, err := os.OpenFile(backupPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) {
		return os.Chmod(backupPath, 0o600)
	}
	if err != nil {
		return err
	}
	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}

type fieldKind int

const (
	fieldTag fieldKind = iota
	fieldIpmiTag
	fieldNetdevTag
	fieldIpmiPassword
	fieldResource
)

var (
	tagFieldPattern      = regexp.MustCompile(`^Tags\[(.+)\]$`)
	ipmiTagFieldPattern  = regexp.MustCompile(`^Ipmi\.Tags\[(.+)\]$`)
	netdevTagPattern     = regexp.MustCompile(`^NetDevs\[(.+)\]\.Tags\[(.+)\]$`)
	resourceFieldPattern = regexp.MustCompile(`^Resources\[(.+)\]$`)

	errNotString = errors.New("value is not a string")
)

const supportedFields = "Tags[NAME], Ipmi.Tags[NAME], " +
	"NetDevs[NET].Tags[NAME], Ipmi.Password, Resources[NAME]"

type fieldSelector struct {
	field string
	label string
	kind  fieldKind
	key1  string
	key2  string
}

func parseFieldSelectors(args []string) ([]fieldSelector, []string, error) {
	selectors := make([]fieldSelector, 0, len(args))
	var labels []string
	seenLabels := make(map[string]bool, len(args))
	seenFields := make(map[string]string, len(args))
	for _, arg := range args {
		selector, err := parseFieldSelector(arg)
		if err != nil {
			return nil, nil, err
		}
		if err := wwenc.ValidateLabel(selector.label); err != nil {
			return nil, nil, fmt.Errorf("%s: %w", arg, err)
		}
		if previous, ok := seenFields[selector.field]; ok {
			return nil, nil, fmt.Errorf("field %q is selected more than once (labels %q and %q)",
				selector.field, previous, selector.label)
		}
		seenFields[selector.field] = selector.label
		selectors = append(selectors, selector)
		if !seenLabels[selector.label] {
			seenLabels[selector.label] = true
			labels = append(labels, selector.label)
		}
	}
	return selectors, labels, nil
}

func parseFieldSelector(arg string) (fieldSelector, error) {
	index := strings.LastIndex(arg, ":")
	if index <= 0 || index == len(arg)-1 {
		return fieldSelector{}, fmt.Errorf("expected FIELD:LABEL, got %q", arg)
	}
	field, label := arg[:index], arg[index+1:]
	selector := fieldSelector{field: field, label: label}

	if field == "Ipmi.Password" {
		selector.kind = fieldIpmiPassword
		return selector, nil
	}
	if match := tagFieldPattern.FindStringSubmatch(field); match != nil {
		selector.kind = fieldTag
		selector.key1 = match[1]
		return selector, nil
	}
	if match := ipmiTagFieldPattern.FindStringSubmatch(field); match != nil {
		selector.kind = fieldIpmiTag
		selector.key1 = match[1]
		return selector, nil
	}
	if match := netdevTagPattern.FindStringSubmatch(field); match != nil {
		selector.kind = fieldNetdevTag
		selector.key1, selector.key2 = match[1], match[2]
		return selector, nil
	}
	if match := resourceFieldPattern.FindStringSubmatch(field); match != nil {
		selector.kind = fieldResource
		selector.key1 = match[1]
		return selector, nil
	}

	return fieldSelector{}, fmt.Errorf("field %q cannot be encrypted; use one of: %s", field, supportedFields)
}

func (s fieldSelector) lookup(profile *node.Profile) (string, bool, error) {
	switch s.kind {
	case fieldTag:
		value, found := profile.Tags[s.key1]
		return value, found, nil
	case fieldIpmiTag:
		if profile.Ipmi == nil {
			return "", false, nil
		}
		value, found := profile.Ipmi.Tags[s.key1]
		return value, found, nil
	case fieldNetdevTag:
		netdev := profile.NetDevs[s.key1]
		if netdev == nil {
			return "", false, nil
		}
		value, found := netdev.Tags[s.key2]
		return value, found, nil
	case fieldIpmiPassword:
		if profile.Ipmi == nil || profile.Ipmi.Password == "" {
			return "", false, nil
		}
		return profile.Ipmi.Password, true, nil
	case fieldResource:
		value, found := profile.Resources[s.key1]
		if !found {
			return "", false, nil
		}
		text, ok := value.(string)
		if !ok {
			return "", false, errNotString
		}
		return text, true, nil
	}
	return "", false, fmt.Errorf("unknown field kind")
}

func (s fieldSelector) set(profile *node.Profile, value string) {
	switch s.kind {
	case fieldTag:
		profile.Tags[s.key1] = value
	case fieldIpmiTag:
		profile.Ipmi.Tags[s.key1] = value
	case fieldNetdevTag:
		profile.NetDevs[s.key1].Tags[s.key2] = value
	case fieldIpmiPassword:
		profile.Ipmi.Password = value
	case fieldResource:
		profile.Resources[s.key1] = value
	}
}
