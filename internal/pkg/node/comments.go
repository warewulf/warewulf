package node

import (
	"strings"

	"github.com/warewulf/warewulf/internal/pkg/util"
	"go.yaml.in/yaml/v4"
)

// discardCommentsLine, while it is in an edit file, keeps the comments in
// the file from being saved.
const discardCommentsLine = "# DISCARD COMMENTS"

// EditHeader returns the header for an edit file whose nodes or profiles
// have no comments: the discard-comments line, a note on it, and, unless
// template is empty, the field template, commented out under "#name:".
func EditHeader(name string, template []string) string {
	header := discardCommentsLine + "\n" +
		"# Comments in this file are not saved while the line above is present.\n" +
		"# To save them, delete that line, this note, and any other comment you\n" +
		"# don't want saved.\n"
	if len(template) > 0 {
		header += "#" + name + ":\n#  " + strings.Join(template, "\n#  ") + "\n"
	}
	return header
}

// DecodeEditYaml decodes the edited text of an edit file into v. If the
// text no longer has the discard-comments line written by EditHeader, it
// also returns the parsed document, with its comments, for
// SetEditComments; otherwise the returned document is nil.
func DecodeEditYaml(text []byte, v interface{}) (*yaml.Node, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(text, &doc); err != nil {
		return nil, err
	}
	if doc.Kind != 0 {
		if err := doc.Decode(v); err != nil {
			return nil, err
		}
	}
	for _, line := range strings.Split(string(text), "\n") {
		if strings.TrimRight(line, " \t\r") == discardCommentsLine {
			return nil, nil
		}
	}
	return &doc, nil
}

// EditYaml encodes v, the nodes or profiles to edit, with their comments
// from section ("nodes" or "nodeprofiles") of nodes.conf, and reports
// whether any of them has a comment.
func (config *NodesYaml) EditYaml(section string, v interface{}) (out []byte, hasComments bool, err error) {
	out, _, err = util.EncodeYamlWithComments(v, config.sectionNode(section))
	if err != nil {
		return nil, false, err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(out, &doc); err != nil {
		return nil, false, err
	}
	return out, hasYamlComments(&doc), nil
}

// CommentsRemoved returns how many entries in section ("nodes" or
// "nodeprofiles") have comments in nodes.conf but none in edited, the
// edited document, so that SetEditComments would remove all of their
// comments. These are the entries ids that were edited, and any other
// existing entry that the edited document replaces. Entries deleted in
// the editor are not counted.
func (config *NodesYaml) CommentsRemoved(section string, ids []string, edited *yaml.Node) (removed int) {
	if edited == nil {
		return 0
	}
	before := yamlEntries(config.sectionNode(section))
	after := make(map[string][2]*yaml.Node)
	entries := editEntries(edited)
	replaced := append([]string{}, ids...)
	seen := make(map[string]bool)
	for _, id := range ids {
		seen[id] = true
	}
	for i := 0; i+1 < len(entries); i += 2 {
		id := entries[i].Value
		after[id] = [2]*yaml.Node{entries[i], entries[i+1]}
		if !seen[id] {
			seen[id] = true
			replaced = append(replaced, id)
		}
	}
	for _, id := range replaced {
		old, ok := before[id]
		if !ok || (!hasYamlComments(old[0]) && !hasYamlComments(old[1])) {
			continue
		}
		if entry, ok := after[id]; ok && !hasYamlComments(entry[0]) && !hasYamlComments(entry[1]) {
			removed++
		}
	}
	return removed
}

// SetEditComments replaces the comments of the nodes or profiles ids in
// section ("nodes" or "nodeprofiles") with those in edited, the edited
// document. Comments removed in the editor are removed from nodes.conf,
// and entries deleted in the editor lose their comments. A comment above
// the first entry or below the last is kept with that entry (see
// editEntries). A nil edited, as DecodeEditYaml returns when comments are
// discarded, changes nothing.
func (config *NodesYaml) SetEditComments(section string, ids []string, edited *yaml.Node) {
	if edited == nil {
		return
	}
	editedEntries := editEntries(edited)

	replaced := make(map[string]bool)
	for _, id := range ids {
		replaced[id] = true
	}
	for i := 0; i+1 < len(editedEntries); i += 2 {
		replaced[editedEntries[i].Value] = true
	}

	entries := config.ensureSectionNode(section)
	var kept []*yaml.Node
	for i := 0; i+1 < len(entries.Content); i += 2 {
		if !replaced[entries.Content[i].Value] {
			kept = append(kept, entries.Content[i], entries.Content[i+1])
		}
	}
	entries.Content = append(kept, editedEntries...)
}

// editEntries returns the key and value nodes of the entries in edited,
// the edited document. A comment above the first entry or below the last
// is parsed as the document's or the mapping's, so it is moved onto that
// entry. Moving them is done once: a second call returns the same entries.
func editEntries(edited *yaml.Node) []*yaml.Node {
	if edited == nil {
		return nil
	}
	var head, foot []string
	if edited.Kind == yaml.DocumentNode && len(edited.Content) == 1 {
		head, foot = []string{edited.HeadComment}, []string{edited.FootComment}
		edited.HeadComment, edited.FootComment = "", ""
		edited = edited.Content[0]
	}
	if edited.Kind != yaml.MappingNode || len(edited.Content) < 2 {
		return nil
	}
	first := edited.Content[0]
	first.HeadComment = joinYamlComments(append(append(head, edited.HeadComment), first.HeadComment)...)
	last := edited.Content[len(edited.Content)-2]
	last.FootComment = joinYamlComments(append([]string{last.FootComment, edited.FootComment}, foot...)...)
	edited.HeadComment, edited.FootComment = "", ""
	return edited.Content
}

// yamlEntries returns the entries of mapping by key, or none if it is not
// a mapping.
func yamlEntries(mapping *yaml.Node) map[string][2]*yaml.Node {
	entries := make(map[string][2]*yaml.Node)
	if mapping == nil || mapping.Kind != yaml.MappingNode {
		return entries
	}
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		entries[mapping.Content[i].Value] = [2]*yaml.Node{mapping.Content[i], mapping.Content[i+1]}
	}
	return entries
}

// hasYamlComments reports whether node or any node in it has a comment.
func hasYamlComments(node *yaml.Node) bool {
	if node == nil {
		return false
	}
	if node.HeadComment != "" || node.LineComment != "" || node.FootComment != "" {
		return true
	}
	for _, child := range node.Content {
		if hasYamlComments(child) {
			return true
		}
	}
	return false
}

// sectionNode returns the value of key section in the parsed document,
// or nil.
func (config *NodesYaml) sectionNode(section string) *yaml.Node {
	if config.doc == nil || len(config.doc.Content) != 1 {
		return nil
	}
	root := config.doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == section {
			return root.Content[i+1]
		}
	}
	return nil
}

// ensureSectionNode returns the mapping for key section in the parsed
// document, creating the document, the key, or the mapping as needed. A
// document with comments but no content, from a file with only comments,
// keeps them.
func (config *NodesYaml) ensureSectionNode(section string) *yaml.Node {
	if config.doc == nil {
		config.doc = &yaml.Node{Kind: yaml.DocumentNode}
	}
	if len(config.doc.Content) != 1 {
		config.doc.Content = []*yaml.Node{{Kind: yaml.MappingNode}}
	}
	root := config.doc.Content[0]
	if root.Kind != yaml.MappingNode {
		root = &yaml.Node{Kind: yaml.MappingNode}
		config.doc.Content[0] = root
	}
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == section {
			if root.Content[i+1].Kind != yaml.MappingNode {
				root.Content[i+1] = &yaml.Node{Kind: yaml.MappingNode}
			}
			return root.Content[i+1]
		}
	}
	key := &yaml.Node{Kind: yaml.ScalarNode, Value: section}
	value := &yaml.Node{Kind: yaml.MappingNode}
	root.Content = append(root.Content, key, value)
	return value
}

// joinYamlComments joins the non-empty comments, separated by a blank line.
func joinYamlComments(comments ...string) string {
	var kept []string
	for _, comment := range comments {
		if comment != "" {
			kept = append(kept, comment)
		}
	}
	return strings.Join(kept, "\n\n")
}

// SetCommentSource sets the document whose comments Dump writes, such as a
// legacy nodes.conf being upgraded.
func (config *NodesYaml) SetCommentSource(doc *yaml.Node) {
	config.doc = doc
}
