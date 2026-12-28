package util

import (
	"fmt"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v4"
)

// ParseYamlDocument parses data as a YAML document, with its comments,
// for EncodeYamlWithComments. go-yaml parses a file with only comments to
// nothing, so for such a file it returns a document with those comments
// at its head and no content. For data with neither, it returns nil.
func ParseYamlDocument(data []byte) (*yaml.Node, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	if doc.Kind != 0 {
		return &doc, nil
	}
	var paragraphs []string
	var lines []string
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#") {
			lines = append(lines, line)
		} else if line == "" && len(lines) > 0 {
			paragraphs = append(paragraphs, strings.Join(lines, "\n"))
			lines = nil
		}
	}
	if len(lines) > 0 {
		paragraphs = append(paragraphs, strings.Join(lines, "\n"))
	}
	if len(paragraphs) == 0 {
		return nil, nil
	}
	return &yaml.Node{Kind: yaml.DocumentNode, HeadComment: strings.Join(paragraphs, "\n\n")}, nil
}

// EncodeYamlWithComments encodes v as EncodeYaml does, with the comments
// from src, a YAML document as parsed from disk, placed on the matching
// keys and list entries. With a nil src, it is EncodeYaml.
//
// dropped describes each comment in src that has no place in v, such as
// a comment on a node that has since been deleted. See MergeYamlComments.
func EncodeYamlWithComments(v interface{}, src *yaml.Node) (out []byte, dropped []string, err error) {
	if src == nil {
		out, err = EncodeYaml(v)
		return out, nil, err
	}
	var body yaml.Node
	if err := body.Encode(v); err != nil {
		return nil, nil, err
	}
	doc := &yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{&body}}
	dropped = MergeYamlComments(doc, src)
	out, err = EncodeYaml(doc)
	return out, dropped, err
}

// MergeYamlComments copies the comments in src onto the matching nodes of
// dst. Mapping entries match by key, and list entries as described for
// mergeYamlSequence. It returns a description, with its path, of each
// comment in src that has no match in dst.
func MergeYamlComments(dst, src *yaml.Node) (dropped []string) {
	if src == nil {
		return nil
	}
	if dst == nil {
		return collectYamlComments(src, "")
	}
	if src.Kind == yaml.DocumentNode && dst.Kind != yaml.DocumentNode && len(src.Content) == 1 {
		src = src.Content[0]
	}
	if dst.Kind == yaml.DocumentNode && src.Kind != yaml.DocumentNode && len(dst.Content) == 1 {
		dst = dst.Content[0]
	}
	mergeYamlComments(dst, src, "", &dropped)
	return dropped
}

func mergeYamlComments(dst, src *yaml.Node, path string, dropped *[]string) {
	copyYamlComments(dst, src)
	switch {
	case src.Kind == yaml.DocumentNode && dst.Kind == yaml.DocumentNode:
		mergeYamlSequence(dst, liftYamlHeader(dst, src), path, false, dropped)
	case src.Kind == yaml.MappingNode && dst.Kind == yaml.MappingNode:
		dstPairs := make(map[string][2]*yaml.Node)
		for i := 0; i+1 < len(dst.Content); i += 2 {
			dstPairs[dst.Content[i].Value] = [2]*yaml.Node{dst.Content[i], dst.Content[i+1]}
		}
		for i := 0; i+1 < len(src.Content); i += 2 {
			srcKey, srcValue := src.Content[i], src.Content[i+1]
			keyPath := yamlPathChild(path, srcKey.Value)
			if pair, ok := dstPairs[srcKey.Value]; ok {
				copyYamlComments(pair[0], srcKey)
				mergeYamlComments(pair[1], srcValue, keyPath, dropped)
				placeEntryLineComment(pair[0], pair[1])
			} else {
				*dropped = append(*dropped, collectYamlComments(srcKey, keyPath)...)
				*dropped = append(*dropped, collectYamlComments(srcValue, keyPath)...)
			}
		}
	case src.Kind == yaml.SequenceNode && dst.Kind == yaml.SequenceNode:
		mergeYamlSequence(dst, src, path, true, dropped)
	default:
		for _, child := range src.Content {
			*dropped = append(*dropped, collectYamlComments(child, path)...)
		}
	}
}

// mergeYamlSequence merges the comments of src's entries into dst's.
// Documents match by position. In a list (indexed), a plain value matches
// the first unused entry in dst with the same value, and a mapping
// matches the first unused mapping in dst with the same value for its
// first key (such as "path: /home"), so that comments follow entries that
// were reordered or inserted. Only after every entry has been matched
// that way do the remaining mappings match by position, and only if the
// list kept its length; any other comment is dropped.
func mergeYamlSequence(dst, src *yaml.Node, path string, indexed bool, dropped *[]string) {
	matches := make([]int, len(src.Content))
	used := make([]bool, len(dst.Content))
	for i, srcChild := range src.Content {
		matches[i] = -1
		if indexed {
			matches[i] = matchYamlListEntry(dst.Content, used, srcChild)
		} else if i < len(dst.Content) {
			matches[i] = i
		}
		if matches[i] != -1 {
			used[matches[i]] = true
		}
	}
	if indexed && len(src.Content) == len(dst.Content) {
		for i, srcChild := range src.Content {
			if matches[i] == -1 && srcChild.Kind != yaml.ScalarNode && !used[i] {
				matches[i] = i
				used[i] = true
			}
		}
	}
	for i, srcChild := range src.Content {
		childPath := path
		if indexed {
			childPath = fmt.Sprintf("%s[%d]", path, i)
		}
		if matches[i] == -1 {
			*dropped = append(*dropped, collectYamlComments(srcChild, childPath)...)
			continue
		}
		mergeYamlComments(dst.Content[matches[i]], srcChild, childPath, dropped)
	}
}

// matchYamlListEntry returns the index of the first unused entry of dst
// that is the same entry as src: a plain value equal to src's, or a
// mapping with the same value for src's first key. It returns -1 if there
// is none.
func matchYamlListEntry(dst []*yaml.Node, used []bool, src *yaml.Node) int {
	for j, dstChild := range dst {
		if used[j] || dstChild.Kind != src.Kind {
			continue
		}
		switch src.Kind {
		case yaml.ScalarNode:
			if dstChild.Value == src.Value {
				return j
			}
		case yaml.MappingNode:
			if len(src.Content) < 2 || src.Content[1].Kind != yaml.ScalarNode {
				return -1
			}
			for k := 0; k+1 < len(dstChild.Content); k += 2 {
				if dstChild.Content[k].Value == src.Content[0].Value {
					if dstChild.Content[k+1].Kind == yaml.ScalarNode && dstChild.Content[k+1].Value == src.Content[1].Value {
						return j
					}
					break
				}
			}
		}
	}
	return -1
}

// placeEntryLineComment moves the comment on the line of a mapping entry
// whose value is a mapping or list to where it is written: on the value
// when it is empty ("key: {} # comment"), and on the key otherwise
// ("key: # comment"). Which of the two holds it changes with the value's
// form, such as when a node's last field is removed.
func placeEntryLineComment(key, value *yaml.Node) {
	if value.Kind != yaml.MappingNode && value.Kind != yaml.SequenceNode {
		return
	}
	comment := key.LineComment
	if comment == "" {
		comment = value.LineComment
	}
	if len(value.Content) == 0 {
		key.LineComment, value.LineComment = "", comment
	} else {
		key.LineComment, value.LineComment = comment, ""
	}
}

// liftYamlHeader keeps a comment at the top of the file there. A comment
// directly above the first key belongs to that key, so if dst's first key
// is a different one, as when the key was removed or the keys are written
// in another order, it is moved to dst's head and a copy of src without
// it is returned. Otherwise src is returned unchanged.
func liftYamlHeader(dst, src *yaml.Node) *yaml.Node {
	if len(src.Content) != 1 || len(dst.Content) != 1 {
		return src
	}
	srcRoot, dstRoot := src.Content[0], dst.Content[0]
	if srcRoot.Kind != yaml.MappingNode || dstRoot.Kind != yaml.MappingNode || len(srcRoot.Content) < 2 {
		return src
	}
	header := srcRoot.Content[0].HeadComment
	if header == "" || (len(dstRoot.Content) > 0 && dstRoot.Content[0].Value == srcRoot.Content[0].Value) {
		return src
	}
	if dst.HeadComment == "" {
		dst.HeadComment = header
	} else {
		dst.HeadComment += "\n\n" + header
	}
	key := *srcRoot.Content[0]
	key.HeadComment = ""
	root := *srcRoot
	root.Content = append([]*yaml.Node{&key}, srcRoot.Content[1:]...)
	doc := *src
	doc.Content = []*yaml.Node{&root}
	return &doc
}

func copyYamlComments(dst, src *yaml.Node) {
	if src.HeadComment != "" {
		dst.HeadComment = src.HeadComment
	}
	if src.LineComment != "" {
		dst.LineComment = src.LineComment
	}
	if src.FootComment != "" {
		dst.FootComment = src.FootComment
	}
}

// collectYamlComments describes every comment in node and its children.
func collectYamlComments(node *yaml.Node, path string) (comments []string) {
	if node == nil {
		return nil
	}
	for _, comment := range []string{node.HeadComment, node.LineComment, node.FootComment} {
		if comment != "" {
			location := path
			if location == "" {
				location = "top of file"
			}
			comments = append(comments, fmt.Sprintf("%s: %s", location, comment))
		}
	}
	switch node.Kind {
	case yaml.MappingNode:
		for i := 0; i+1 < len(node.Content); i += 2 {
			keyPath := yamlPathChild(path, node.Content[i].Value)
			comments = append(comments, collectYamlComments(node.Content[i], keyPath)...)
			comments = append(comments, collectYamlComments(node.Content[i+1], keyPath)...)
		}
	case yaml.SequenceNode:
		for i, child := range node.Content {
			comments = append(comments, collectYamlComments(child, fmt.Sprintf("%s[%d]", path, i))...)
		}
	default:
		for _, child := range node.Content {
			comments = append(comments, collectYamlComments(child, path)...)
		}
	}
	return comments
}

// yamlPathChild appends key to a dotted path, quoting a key that contains
// a dot or is empty.
func yamlPathChild(path, key string) string {
	if key == "" || strings.ContainsAny(key, ".[]\"") {
		key = strconv.Quote(key)
	}
	if path == "" {
		return key
	}
	return path + "." + key
}
