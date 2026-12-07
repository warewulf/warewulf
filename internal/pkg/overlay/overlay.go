package overlay

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"text/template"
	"text/template/parse"

	"github.com/Masterminds/sprig/v3"
	"github.com/coreos/go-systemd/v22/unit"

	"github.com/warewulf/warewulf/internal/pkg/config"
	"github.com/warewulf/warewulf/internal/pkg/node"
	"github.com/warewulf/warewulf/internal/pkg/util"
	"github.com/warewulf/warewulf/internal/pkg/wwlog"
)

var ErrDoesNotExist = fmt.Errorf("overlay does not exist")

// Overlay represents an overlay directory path.
type Overlay string

// Name returns the base name of the overlay directory.
//
// This is derived from the full path of the overlay.
func (overlay Overlay) Name() string {
	return path.Base(overlay.Path())
}

// Path returns the string representation of the overlay path.
//
// This method allows the Overlay type to be easily converted back to its
// underlying string representation.
func (overlay Overlay) Path() string {
	return string(overlay)
}

// Rootfs returns the path to the root filesystem (rootfs) within the overlay.
//
// If the "rootfs" directory exists inside the overlay path, it returns the
// path to the "rootfs" directory. Otherwise, it checks if the overlay path
// itself is a directory and returns that. If neither exists, it defaults to
// returning the "rootfs" path.
func (overlay Overlay) Rootfs() string {
	rootfs := path.Join(overlay.Path(), "rootfs")
	if util.IsDir(rootfs) {
		return rootfs
	} else if util.IsDir(overlay.Path()) {
		return overlay.Path()
	} else {
		return rootfs
	}
}

// File constructs a full path to a file within the overlay's root filesystem.
//
// Parameters:
//   - filePath: The relative path of the file within the overlay.
//
// Returns:
//   - The full path to the specified file in the overlay's rootfs.
//     If the specified path is not contained within the overlay, the empty string is returned.
func (overlay Overlay) File(filePath string) string {
	rootfs := overlay.Rootfs()
	fullPath := path.Join(rootfs, filePath)
	cleanPath := filepath.Clean(fullPath)
	cleanRootfs := filepath.Clean(rootfs)
	rel, err := filepath.Rel(cleanRootfs, cleanPath)
	if err != nil {
		return ""
	}

	if strings.HasPrefix(rel, "..") {
		return ""
	}

	return cleanPath
}

// Exists checks whether the overlay path exists and is a directory.
//
// Returns:
//   - true if the overlay path exists and is a directory; false otherwise.
func (overlay Overlay) Exists() bool {
	return util.IsDir(overlay.Path())
}

// IsSiteOverlay determines whether the overlay is a site overlay.
//
// A site overlay is identified by its parent directory matching the configured
// site overlay directory path.
//
// Returns:
//   - true if the overlay is a site overlay; false otherwise.
func (overlay Overlay) IsSiteOverlay() bool {
	siteDir := filepath.Clean(config.Get().Paths.SiteOverlaydir())
	overlayPath := filepath.Clean(overlay.Path())
	if rel, err := filepath.Rel(siteDir, overlayPath); err != nil {
		return false
	} else {
		return !strings.HasPrefix(rel, "..")
	}
}

// IsDistributionOverlay determines whether the overlay is a distribution overlay.
//
// A distribution overlay is identified by its parent directory matching the configured
// distribution overlay directory path.
//
// Returns:
//   - true if the overlay is a distribution overlay; false otherwise.
func (overlay Overlay) IsDistributionOverlay() bool {
	siteDir := filepath.Clean(config.Get().Paths.DistributionOverlaydir())
	overlayPath := filepath.Clean(overlay.Path())
	if rel, err := filepath.Rel(siteDir, overlayPath); err != nil {
		return false
	} else {
		return !strings.HasPrefix(rel, "..")
	}
}

func (overlay Overlay) AddFile(filePath string, content []byte, parents bool, force bool) error {
	wwlog.Info("Creating file %s in overlay %s, force: %v", filePath, overlay.Name(), force)

	if !overlay.IsSiteOverlay() {
		siteOverlay, err := overlay.CloneToSite()
		if err != nil {
			return fmt.Errorf("failed to clone distribution overlay '%s' to site overlay: %w", overlay.Name(), err)
		}
		// replace the overlay with newly created siteOverlay
		overlay = siteOverlay
	}
	fullPath := overlay.File(filePath)
	// create necessary parent directories
	if parents {
		if err := os.MkdirAll(path.Dir(fullPath), 0o755); err != nil {
			return fmt.Errorf("failed to create parent directories for %s: %w", fullPath, err)
		}
	}

	// if the file already exists and force is false, return an error
	if util.IsFile(fullPath) {
		if force {
			return os.WriteFile(fullPath, content, 0o644)
		}
		return fmt.Errorf("file %s already exists in overlay %s", filePath, overlay.Name())
	}

	return os.WriteFile(fullPath, content, 0o644)
}

func (overlay Overlay) Delete(force bool) (err error) {
	wwlog.Info("Deleting overlay %s, force: %v", overlay.Name(), force)
	if overlay.IsDistributionOverlay() {
		return fmt.Errorf("cannot delete a distribution overlay: %s", overlay.Name())
	}
	if force {
		err := os.RemoveAll(overlay.Path())
		if err != nil {
			return fmt.Errorf("failed to delete overlay forcely: %w", err)
		}
	} else {
		// remove rootfs at first
		if err = os.Remove(overlay.Rootfs()); err != nil {
			return fmt.Errorf("failed to delete overlay: %w", err)
		}
		if overlay.Exists() {
			if err = os.Remove(overlay.Path()); err != nil {
				return fmt.Errorf("failed to delete overlay: %w", err)
			}
		}
	}
	return nil
}

// DeleteFile deletes a file or the entire overlay directory.
// before deletion.
func (overlay Overlay) DeleteFile(filePath string, force, cleanup bool) (err error) {
	wwlog.Info("Deleting file %s from overlay %s, force: %v, cleanup: %v", filePath, overlay.Name(), force, cleanup)
	// first check if file exists
	if !util.IsFile(overlay.File(filePath)) {
		return fmt.Errorf("file %s does not exist in overlay %s", filePath, overlay.Name())
	}
	if overlay.IsDistributionOverlay() {
		siteOverlay, err := overlay.CloneToSite()
		if err != nil {
			return fmt.Errorf("failed to clone distribution overlay '%s' to site overlay: %w", overlay.Name(), err)
		}
		// replace the overlay with newly created siteOverlay
		overlay = siteOverlay
	}
	fullPath := overlay.File(filePath)
	if force {
		if err := os.RemoveAll(fullPath); err != nil {
			return fmt.Errorf("failed to delete file %s from overlay %s: %w", filePath, overlay.Name(), err)
		}
	} else {
		if err := os.Remove(fullPath); err != nil {
			return fmt.Errorf("failed to delete file %s from overlay %s: %w", filePath, overlay.Name(), err)
		}
	}

	if cleanup {
		// cleanup the empty parents
		i := path.Dir(fullPath)
		for i != overlay.Rootfs() {
			wwlog.Debug("Evaluating directory to remove: %s", i)
			err := os.Remove(i)
			if err != nil {
				// if the directory is not empty, we stop here
				if !os.IsNotExist(err) {
					wwlog.Debug("Could not remove directory %s: %v", i, err)
				}
				break
			}
			wwlog.Debug("Removed empty directory: %s", i)
			i = path.Dir(i)
		}
	}
	return nil
}

// chmod for the given path in the overlay
func (overlay Overlay) Chmod(path string, mode uint64) (err error) {
	if !overlay.IsSiteOverlay() {
		overlay, err = overlay.CloneToSite()
		if err != nil {
			return err
		}
	}
	fullPath := overlay.File(path)
	if !util.IsFile(fullPath) && !util.IsDir(fullPath) {
		return fmt.Errorf("file does not exist within overlay: %s:%s", overlay.Name(), fullPath)
	}

	return os.Chmod(fullPath, os.FileMode(mode))
}

// chown file or dir in overlay
func (overlay Overlay) Chown(path string, uid, gid int) (err error) {
	if !overlay.IsSiteOverlay() {
		overlay, err = overlay.CloneToSite()
		if err != nil {
			return err
		}
	}
	fullPath := overlay.File(path)
	if !util.IsFile(fullPath) && !util.IsDir(fullPath) {
		return fmt.Errorf("file does not exist within overlay: %s:%s", overlay.Name(), fullPath)
	}
	return os.Chown(fullPath, uid, gid)
}

func (overlay Overlay) Mkdir(path string, mode int32) (err error) {
	if !overlay.IsSiteOverlay() {
		overlay, err = overlay.CloneToSite()
		if err != nil {
			return err
		}
	}
	fullPath := overlay.File(path)
	if util.IsFile(fullPath) || util.IsDir(fullPath) {
		wwlog.Warn("path already exists, overwriting permissions: %s:%s", overlay.Name(), fullPath)
	}
	return os.MkdirAll(fullPath, os.FileMode(mode))
}

// FieldInfo contains detailed type information about a template variable
type FieldInfo struct {
	Field       reflect.StructField // Complete field metadata including tags
	ParentType  reflect.Type        // The containing struct type
	FullPath    string              // Full path like ".NetDevs.Ipaddr6"
	VarName     string              // Original variable name from template
	Replacement string              // Canonical .Config path for a deprecated root variable
	RangePath   string              // Collection containing a field referenced through range dot
	Unknown     bool                // The template can bind this expression to different sources
}

// templateScope records the type and absolute path of dot or a named variable.
// For a range element, rangePath identifies the collection of possible values.
type templateScope struct {
	typ       reflect.Type
	path      string
	rangePath string
}

// ParseVarFields returns detailed type information for each variable in the template
// by using reflection to resolve the actual struct fields being referenced.
func (overlay Overlay) ParseVarFields(file string) map[string]FieldInfo {
	if !strings.HasSuffix(file, ".ww") {
		return nil
	}
	fullPath := overlay.File(file)
	if !util.IsFile(fullPath) {
		wwlog.Error("Template file does not exist in overlay %s: %s", overlay.Name(), file)
		return nil
	}

	renderState := &RenderedTemplate{
		Files: []*RenderedFile{
			{Name: ""},
		},
	}
	renderWriter := &multiFileWriter{current: &renderState.Files[0].Buffer}
	funcMap := buildTemplateFuncMap(fullPath, TemplateStruct{}, renderState, renderWriter)
	tmpl, err := template.New(path.Base(fullPath)).Option("missingkey=default").Funcs(funcMap).ParseFiles(fullPath)
	if err != nil {
		wwlog.Error("Could not parse template file %s: %s", fullPath, err)
		return nil
	}

	inspection := templateInspection{
		tmpl: tmpl, fields: make(map[string][]FieldInfo),
		writes: make(map[*parse.BranchNode]map[string]bool),
		active: make(map[string]bool), visited: make(map[templateCall]bool),
	}
	for _, t := range tmpl.Templates() {
		if t.Tree != nil {
			inspection.assignedOutside(t.Root)
		}
	}
	inspection.call(tmpl.Name(), templateScope{typ: reflect.TypeFor[TemplateStruct]()})
	return inspection.result()
}

// ParseCommentVars parses a template file for comments that contain variable documentations.
// The comments must be in the format `{{/* key: value */}}`. The content is parsed as YAML.
func (overlay Overlay) ParseCommentVars(file string) (retMap map[string]string) {
	retMap = make(map[string]string)
	if !strings.HasSuffix(file, ".ww") {
		return nil
	}
	fullPath := overlay.File(file)
	if !util.IsFile(fullPath) {
		wwlog.Error("Template file does not exist in overlay %s: %s", overlay.Name(), file)
		return nil
	}

	content, err := os.ReadFile(fullPath)
	if err != nil {
		wwlog.Error("Could not read template file %s: %s", fullPath, err)
		return nil
	}

	re := regexp.MustCompile(`{{-?\s*/\*\s*(.*?):\s*(.*?)\s*\*/\s*-?}}`)
	matches := re.FindAllStringSubmatch(string(content), -1)
	if len(matches) > 0 {
		wwlog.Debug("matches: %v len(%d:%d)", matches, len(matches), len(matches[0]))
	} else {
		wwlog.Debug("matches: [] len(0)")
	}
	for i := range matches {
		if len(matches[i]) > 2 {
			retMap[matches[i][1]] = matches[i][2]
		}
	}
	return
}

// assignedOutside records which existing bindings a branch body can change.
// Declarations are local from their declaration to the end of their list.
// This pass also finds writes that can affect earlier uses on a later loop
// iteration, without executing the template or guessing the collection size.
func (i *templateInspection) assignedOutside(list *parse.ListNode) map[string]bool {
	writes := make(map[string]bool)
	if list == nil {
		return writes
	}
	locals := make(map[string]bool)
	for _, stmt := range list.Nodes {
		var branch *parse.BranchNode
		var pipe *parse.PipeNode
		switch n := stmt.(type) {
		case *parse.ActionNode:
			pipe = n.Pipe
		case *parse.TemplateNode:
			pipe = n.Pipe
		case *parse.IfNode:
			branch = &n.BranchNode
		case *parse.RangeNode:
			branch = &n.BranchNode
		case *parse.WithNode:
			branch = &n.BranchNode
		}
		if branch != nil {
			pipe = branch.Pipe
			bodyWrites := i.assignedOutside(branch.List)
			maps.Copy(bodyWrites, i.assignedOutside(branch.ElseList))
			if !pipe.IsAssign {
				for _, decl := range pipe.Decl {
					delete(bodyWrites, decl.Ident[0])
				}
			}
			i.writes[branch] = bodyWrites
			for name := range bodyWrites {
				if !locals[name] {
					writes[name] = true
				}
			}
		}
		if pipe != nil {
			pipelineAssignments(pipe, func(name string) {
				if !locals[name] {
					writes[name] = true
				}
			})
			if !pipe.IsAssign && branch == nil {
				for _, decl := range pipe.Decl {
					locals[decl.Ident[0]] = true
				}
			}
		}
	}
	return writes
}

// Arguments can contain assignments, e.g. and ($ctx = .) true.
func pipelineAssignments(n parse.Node, write func(string)) {
	switch n := n.(type) {
	case *parse.PipeNode:
		for _, cmd := range n.Cmds {
			for _, arg := range cmd.Args {
				pipelineAssignments(arg, write)
			}
		}
		if n.IsAssign {
			for _, decl := range n.Decl {
				write(decl.Ident[0])
			}
		}
	case *parse.ChainNode:
		pipelineAssignments(n.Node, write)
	}
}

type templateInspection struct {
	tmpl    *template.Template
	fields  map[string][]FieldInfo
	writes  map[*parse.BranchNode]map[string]bool
	active  map[string]bool
	visited map[templateCall]bool
}

type templateCall struct {
	name string
	dot  templateScope
}

var dynamicScope = templateScope{typ: reflect.TypeFor[any]()}

func (i *templateInspection) call(name string, dot templateScope) {
	call := templateCall{name: name, dot: dot}
	recursive := i.active[name]
	if recursive && !i.visited[call] {
		// A recursive call may receive a different dot at each depth.
		// Inspect that body once with an unknown receiver.
		call.dot = dynamicScope
	}
	if i.visited[call] {
		return
	}
	t := i.tmpl.Lookup(name)
	if t == nil || t.Tree == nil || t.Root == nil {
		return
	}
	i.active[name], i.visited[call] = true, true
	i.walk(t.Root, call.dot, map[string]templateScope{"$": call.dot})
	i.active[name] = recursive
}

func (i *templateInspection) record(name string, field FieldInfo) {
	for _, prev := range i.fields[name] {
		if prev.FullPath == field.FullPath && prev.RangePath == field.RangePath && prev.Replacement == field.Replacement && prev.Unknown == field.Unknown {
			return
		}
	}
	i.fields[name] = append(i.fields[name], field)
}

func (i *templateInspection) result() map[string]FieldInfo {
	fields := make(map[string]FieldInfo)
	for name, entries := range i.fields {
		for _, field := range entries {
			label := name
			if len(entries) > 1 {
				origin := field.FullPath
				switch {
				case field.Unknown:
					origin = "dynamic"
				case field.Replacement != "":
					origin = "deprecated alias for " + field.Replacement
				case field.RangePath != "":
					origin += " in range " + field.RangePath
				case origin == "":
					origin = "$"
				}
				label = fmt.Sprintf("%s (%s)", name, origin)
			}
			fields[label] = field
		}
	}
	return fields
}

func (i *templateInspection) walk(n parse.Node, dot templateScope, vars map[string]templateScope) {
	switch n := n.(type) {
	case *parse.ActionNode:
		i.arguments(n.Pipe, dot, vars)
		if len(n.Pipe.Decl) > 0 {
			value := pipelineScope(n.Pipe, dot, vars)
			for _, decl := range n.Pipe.Decl {
				vars[decl.Ident[0]] = value
			}
		}
	case *parse.ListNode:
		if n != nil {
			for _, child := range n.Nodes {
				i.walk(child, dot, vars)
			}
		}
	case *parse.IfNode:
		i.branch(&n.BranchNode, dot, vars)
	case *parse.WithNode:
		i.branch(&n.BranchNode, dot, vars)
	case *parse.RangeNode:
		i.branch(&n.BranchNode, dot, vars)
	case *parse.TemplateNode:
		i.walk(n.Pipe, dot, vars)
		i.call(n.Name, pipelineScope(n.Pipe, dot, vars))
	case *parse.PipeNode:
		if n != nil {
			i.arguments(n, dot, vars)
			// An argument to and/or may be skipped at execution time.
			for _, decl := range n.Decl {
				vars[decl.Ident[0]] = dynamicScope
			}
		}
	case *parse.ChainNode:
		i.walk(n.Node, dot, vars)
		i.reference(n, dot, vars)
	case *parse.FieldNode, *parse.VariableNode:
		i.reference(n, dot, vars)
	}
}

func (i *templateInspection) arguments(pipe *parse.PipeNode, dot templateScope, vars map[string]templateScope) {
	for _, cmd := range pipe.Cmds {
		for _, arg := range cmd.Args {
			i.walk(arg, dot, vars)
		}
	}
}

func (i *templateInspection) branch(b *parse.BranchNode, dot templateScope, outer map[string]templateScope) {
	i.arguments(b.Pipe, dot, outer)
	source := pipelineScope(b.Pipe, dot, outer)
	vars := maps.Clone(outer)
	for _, decl := range b.Pipe.Decl {
		name := decl.Ident[0]
		vars[name] = source
		if b.Pipe.IsAssign {
			outer[name] = source
		}
	}
	bodyDot := dot
	bodyVars := maps.Clone(vars)
	switch b.Type() {
	case parse.NodeWith:
		bodyDot = source
	case parse.NodeRange:
		// External writes from earlier iterations can reach this body.
		for name := range i.writes[b] {
			bodyVars[name] = dynamicScope
		}
		bodyDot = dynamicScope
		key := dynamicScope
		switch source.typ.Kind() {
		case reflect.Array, reflect.Slice, reflect.Map:
			bodyDot = templateScope{typ: source.typ.Elem(), path: source.path, rangePath: source.path}
			if source.typ.Kind() == reflect.Map {
				key.typ = source.typ.Key()
			} else {
				key.typ = reflect.TypeFor[int]()
			}
			key.rangePath = source.path
		}
		if count := len(b.Pipe.Decl); count > 0 {
			bodyVars[b.Pipe.Decl[count-1].Ident[0]] = bodyDot
			if count == 2 {
				bodyVars[b.Pipe.Decl[0].Ident[0]] = key
			}
			if b.Pipe.IsAssign {
				for _, decl := range b.Pipe.Decl {
					outer[decl.Ident[0]] = dynamicScope
				}
			}
		}
	}
	i.walk(b.List, bodyDot, bodyVars)
	i.walk(b.ElseList, dot, vars)
	// A conditional assignment, a loop with no iterations, or an early
	// break can each leave the outer variable bound to a different value.
	for name := range i.writes[b] {
		outer[name] = dynamicScope
	}
}

// fieldReference flattens simple (possibly parenthesized) selectors before
// looking up the type. An arbitrary function pipeline has no known source.
func fieldReference(n parse.Node, dot templateScope, vars map[string]templateScope) (templateScope, []string) {
	switch n := n.(type) {
	case *parse.DotNode:
		return dot, nil
	case *parse.FieldNode:
		return dot, n.Ident
	case *parse.VariableNode:
		if scope, ok := vars[n.Ident[0]]; ok {
			return scope, n.Ident[1:]
		}
	case *parse.PipeNode:
		if n != nil && len(n.Cmds) == 1 && len(n.Cmds[0].Args) == 1 {
			return fieldReference(n.Cmds[0].Args[0], dot, vars)
		}
	case *parse.ChainNode:
		base, fields := fieldReference(n.Node, dot, vars)
		return base, append(slices.Clone(fields), n.Field...)
	}
	return dynamicScope, nil
}

func pipelineScope(pipe *parse.PipeNode, dot templateScope, vars map[string]templateScope) templateScope {
	scope, fields := fieldReference(pipe, dot, vars)
	if len(fields) == 0 {
		return scope
	}
	if info := resolveFieldChain(scope.typ, fields, scope.path); info != nil {
		return templateScope{typ: info.Field.Type, path: info.FullPath, rangePath: scope.rangePath}
	}
	return dynamicScope
}

func (i *templateInspection) reference(n parse.Node, dot templateScope, vars map[string]templateScope) {
	scope, fields := fieldReference(n, dot, vars)
	name := n.String()
	if len(fields) == 0 {
		// A bare local is only shown if the template documents it.
		i.record(name, FieldInfo{VarName: name, ParentType: scope.typ, FullPath: scope.path, RangePath: scope.rangePath})
		return
	}
	if scope.typ == dynamicScope.typ {
		i.record(name, FieldInfo{VarName: name, Unknown: true})
		return
	}
	info := resolveFieldChain(scope.typ, fields, scope.path)
	if info == nil {
		// Older node predicates may expose field metadata under a P suffix.
		backing := slices.Clone(fields)
		backing[len(backing)-1] += "P"
		info = resolveFieldChain(scope.typ, backing, scope.path)
	}
	if info == nil {
		// Preserve the existing variable summary for calls on a field such
		// as $dev.OnBoot.BoolDefaultTrue.
		if _, ok := n.(*parse.VariableNode); ok && len(fields) > 1 {
			info = resolveFieldChain(scope.typ, fields[:len(fields)-1], scope.path)
			name = strings.TrimSuffix(name, "."+fields[len(fields)-1])
		}
	}
	if info != nil {
		info.VarName, info.RangePath = name, scope.rangePath
		if _, ok := n.(*parse.FieldNode); ok && scope.path != "" {
			name = info.FullPath
		}
		i.record(name, *info)
	}
}

// resolveFieldChain walks a chain of field identifiers (like ["Ipmi", "Ipaddr"])
// and returns the final field's information using reflection.
// Methods are resolved and reported. If a method has a backing field with "P" suffix,
// the backing field's metadata is used; otherwise, the method's return type is used.
func resolveFieldChain(rootType reflect.Type, idents []string, basePath string) *FieldInfo {
	if rootType.Kind() == reflect.Pointer {
		rootType = rootType.Elem()
	}

	if len(idents) == 0 {
		return nil
	}

	// A reference through $ still starts at the template root inside range
	// or with. Identically named fields on node data keep their own meaning.
	var replacement string
	if rootType == reflect.TypeFor[TemplateStruct]() {
		basePath = ""
		if name, ok := deprecatedConfigFields[idents[0]]; ok {
			replacement = ".Config." + strings.Join(append([]string{name}, idents[1:]...), ".")
		}
	}
	fullPath := basePath + "." + strings.Join(idents, ".")
	if replacement != "" {
		fullPath = replacement
	}
	currentType := rootType
	var finalField reflect.StructField
	var parentType reflect.Type

	for i, fieldName := range idents {
		if currentType.Kind() != reflect.Struct {
			return nil
		}

		field, found := currentType.FieldByName(fieldName)
		if found && !field.IsExported() {
			return nil
		}
		if !found {
			// Field not found - try to find a method with this name
			// This handles methods like DiskList(), PartitionList(), Id(), ShouldExist()
			ptrType := reflect.PointerTo(currentType)
			method, methodFound := ptrType.MethodByName(fieldName)
			if !methodFound {
				return nil
			}

			// Get the method's return type (first return value)
			methodType := method.Type
			if methodType.NumOut() == 0 {
				return nil
			}
			returnType := methodType.Out(0)

			// Check if there's a backing field with "P" suffix
			// Only methods with backing fields should be reported as user-facing variables
			backingFieldName := fieldName + "P"
			backingField, backingFound := currentType.FieldByName(backingFieldName)

			// For the last identifier in the chain
			if i == len(idents)-1 {
				if backingFound {
					// Use the backing field's metadata (tags) but the method's return type
					// This gives us the documentation from ShouldExistP but the type from ShouldExist()
					finalField = reflect.StructField{
						Name: fieldName,
						Type: returnType, // Use method's return type, not backing field's type
						Tag:  backingField.Tag,
					}
					parentType = currentType
					currentType = returnType
				} else {
					// No backing field - create a field with the method's return type
					// This allows documenting methods via comments
					finalField = reflect.StructField{
						Name: fieldName,
						Type: returnType,
					}
					parentType = currentType
					currentType = returnType
				}
			} else {
				// Not the last identifier - we're in the middle of a chain (e.g., DiskList in node.DiskList.PartitionList)
				// Continue walking with the method's return type for type resolution
				parentType = currentType
				currentType = returnType

				// We don't have a real field yet, just continue to next identifier
				// Don't set finalField here as we need to keep walking
				continue
			}
		} else {
			// Field found
			finalField = field
			parentType = currentType
			currentType = field.Type
		}

		// Dereference pointer types for next iteration
		if currentType.Kind() == reflect.Pointer {
			currentType = currentType.Elem()
		}

		// For map types, remaining identifiers are map keys, not fields
		if currentType.Kind() == reflect.Map && i < len(idents)-1 {
			// Create a synthetic field with the map's value type
			// For Tags (map[string]string), accessing Tags.key should return string, not map[string]string
			valueType := currentType.Elem()
			return &FieldInfo{
				Field: reflect.StructField{
					Name: idents[len(idents)-1], // Use the last key as the field name
					Type: valueType,             // Use the map's value type
				},
				ParentType:  parentType,
				FullPath:    fullPath,
				Replacement: replacement,
			}
		}
	}

	return &FieldInfo{
		Field:       finalField,
		ParentType:  parentType,
		FullPath:    fullPath,
		Replacement: replacement,
	}
}

func BuildAllOverlays(nodes []node.Node, allNodes []node.Node, workerCount int) error {
	nodeChan := make(chan node.Node, len(nodes))
	errChan := make(chan error, len(nodes)*2)

	var wg sync.WaitGroup
	worker := func() {
		for n := range nodeChan {
			wwlog.Info("Building system overlay image for %s", n.Id())
			wwlog.Debug("System overlays for %s: [%s]", n.Id(), strings.Join(n.SystemOverlay, ", "))
			if len(n.SystemOverlay) < 1 {
				wwlog.Warn("No system overlays defined for %s", n.Id())
			}
			if err := BuildOverlay(n, allNodes, "system", n.SystemOverlay); err != nil {
				errChan <- fmt.Errorf("could not build system overlays %v for node %s: %w", n.SystemOverlay, n.Id(), err)
			}

			wwlog.Info("Building runtime overlay image for %s", n.Id())
			wwlog.Debug("Runtime overlays for %s: [%s]", n.Id(), strings.Join(n.RuntimeOverlay, ", "))
			if len(n.RuntimeOverlay) < 1 {
				wwlog.Warn("No runtime overlays defined for %s", n.Id())
			}
			if err := BuildOverlay(n, allNodes, "runtime", n.RuntimeOverlay); err != nil {
				errChan <- fmt.Errorf("could not build runtime overlays %v for node %s: %w", n.RuntimeOverlay, n.Id(), err)
			}
		}
		wg.Done()
	}

	for i := 0; i < workerCount; i++ {
		wg.Add(1)
		go worker()
	}
	for _, n := range nodes {
		nodeChan <- n
	}
	close(nodeChan)

	wg.Wait()
	close(errChan)

	for err := range errChan {
		return err
	}
	return nil
}

/*
Build the named overlays for the host, in order, with files from the
rightmost overlay taking precedence.
*/
func BuildHostOverlay(overlayNames ...string) error {
	build, err := hostOverlaysToBuild(overlayNames)
	if err != nil {
		return err
	}
	if len(build) == 0 {
		return nil
	}

	hostname, _ := os.Hostname()
	hostData := node.NewNode(hostname)
	wwlog.Info("Building overlays for %s: %s", hostname, strings.Join(build, ", "))
	registry, err := node.New()
	if err != nil {
		return err
	}
	var allNodes []node.Node
	allNodes, err = registry.FindAllNodes()
	if err != nil {
		return err
	}
	return buildOverlayIndir(hostData, allNodes, build, "/", true)
}

// hostOverlaysToBuild filters the named host overlays down to those that
// exist, in the order given. Overlays are only ever built for the host
// because a service named them: there is no implicit addition of the
// legacy `host` overlay, which would otherwise apply every service's
// configuration during every `wwctl configure` subcommand.
func hostOverlaysToBuild(overlayNames []string) ([]string, error) {
	var build []string
	for _, overlayName := range overlayNames {
		ok, err := checkHostOverlay(overlayName)
		if err != nil {
			return nil, err
		}
		if ok {
			build = append(build, overlayName)
		}
	}
	return build, nil
}

// checkHostOverlay reports whether a host overlay exists and warns if its
// rootfs permissions are insecure.
func checkHostOverlay(overlayName string) (bool, error) {
	overlay_, err := Get(overlayName)
	if errors.Is(err, ErrDoesNotExist) {
		wwlog.Warn("Skipping host overlay %s: overlay does not exist", overlayName)
		return false, nil
	} else if err != nil {
		return false, err
	}
	stats, err := os.Stat(overlay_.Rootfs())
	if err != nil {
		return false, fmt.Errorf("could not build host overlay %s: %w", overlayName, err)
	}
	// Host overlays are applied to the Warewulf server's own / as root, so
	// anyone who can write to one can modify this system.
	if stats.Mode().Perm()&0o022 != 0 {
		wwlog.SecWarn("Host overlay %s: %s is writable by group or other (%#o)."+
			" Its contents are applied to / as root.",
			overlayName, overlay_.Rootfs(), stats.Mode().Perm())
	}
	return true, nil
}

/*
Get all overlays present in warewulf
*/
func FindOverlays() (overlayList []string) {
	dotfilecheck, _ := regexp.Compile(`^\..*`)
	controller := config.Get()
	var files []fs.DirEntry
	if distfiles, err := os.ReadDir(controller.Paths.DistributionOverlaydir()); err != nil {
		wwlog.Warn("error reading overlays from %s: %s", controller.Paths.DistributionOverlaydir(), err)
	} else {
		files = append(files, distfiles...)
	}
	if sitefiles, err := os.ReadDir(controller.Paths.SiteOverlaydir()); err != nil {
		wwlog.Warn("error reading overlays from %s: %s", controller.Paths.SiteOverlaydir(), err)
	} else {
		files = append(files, sitefiles...)
	}
	for _, file := range files {
		wwlog.Debug("Evaluating overlay source: %s", file.Name())
		isdotfile := dotfilecheck.MatchString(file.Name())

		if file.IsDir() && !isdotfile && !slices.Contains(overlayList, file.Name()) {
			overlayList = append(overlayList, file.Name())
		}
	}
	return overlayList
}

/*
Build the given overlays for a node and create an image for them
*/
func BuildOverlay(nodeConf node.Node, allNodes []node.Node, context string, overlayNames []string) error {
	if len(overlayNames) == 0 && context == "" {
		return nil
	}

	// create the dir where the overlay images will reside
	var name string
	if context != "" {
		name = fmt.Sprintf("%s %s overlay", nodeConf.Id(), context)
	} else {
		name = fmt.Sprintf("%s overlay/%v", nodeConf.Id(), overlayNames)
	}
	overlayImage := Image(nodeConf.Id(), context, overlayNames)
	overlayImageDir := path.Dir(overlayImage)

	err := os.MkdirAll(overlayImageDir, 0o750)
	if err != nil {
		return fmt.Errorf("failed to create directory for %s: %s: %w", name, overlayImageDir, err)
	}

	wwlog.Debug("Created directory for %s: %s", name, overlayImageDir)

	buildDir, err := os.MkdirTemp(os.TempDir(), ".wwctl-overlay-")
	if err != nil {
		return fmt.Errorf("failed to create temporary directory for %s: %w", name, err)
	}
	defer func() {
		if err := os.RemoveAll(buildDir); err != nil {
			wwlog.Warn("failed to remove temporary build directory %s: %s", buildDir, err)
		}
	}()

	wwlog.Debug("Created temporary directory for %s: %s", name, buildDir)

	err = BuildOverlayIndir(nodeConf, allNodes, overlayNames, buildDir)
	if err != nil {
		return fmt.Errorf("failed to generate files for %s: %w", name, err)
	}

	wwlog.Debug("Generated files for %s", name)

	err = util.BuildFsImage(
		name,
		buildDir,
		overlayImage,
		[]string{"*"},
		[]string{},
		// ignore cross-device files
		true,
		"newc")

	return err
}

// Build the given overlays for a node in the given directory.
func BuildOverlayIndir(nodeData node.Node, allNodes []node.Node, overlayNames []string, outputDir string) error {
	return buildOverlayIndir(nodeData, allNodes, overlayNames, outputDir, false)
}

// buildOverlayIndir builds the given overlays into outputDir. hostOverlay
// marks the build as being for the Warewulf server itself rather than for
// a node, and is exposed to templates as .HostOverlay.
func buildOverlayIndir(nodeData node.Node, allNodes []node.Node, overlayNames []string, outputDir string, hostOverlay bool) error {
	if len(overlayNames) == 0 {
		return nil
	}
	if !util.IsDir(outputDir) {
		return fmt.Errorf("output must a be a directory: %s", outputDir)
	}

	if !util.ValidString("^[a-zA-Z0-9-._:]+$", strings.Join(overlayNames, "")) {
		return fmt.Errorf("overlay names contains illegal characters: %v", overlayNames)
	}

	wwlog.Verbose("Processing node/overlays: %s/%s", nodeData.Id(), strings.Join(overlayNames, ","))
	for _, overlayName := range overlayNames {
		wwlog.Verbose("Building overlay %s for node %s in %s", overlayName, nodeData.Id(), outputDir)
		overlayRootfs, err := Get(overlayName)
		if err != nil {
			return err
		}

		wwlog.Debug("Walking the overlay structure: %s", overlayRootfs.Rootfs())
		err = filepath.Walk(overlayRootfs.Rootfs(), func(walkPath string, info os.FileInfo, err error) error {
			if err != nil {
				return fmt.Errorf("error for %s: %w", walkPath, err)
			}
			wwlog.Debug("Found overlay file: %s", walkPath)

			relPath, relErr := filepath.Rel(overlayRootfs.Rootfs(), walkPath)
			if relErr != nil {
				wwlog.Warn("Error computing relative path for %s: %v", walkPath, relErr)
				return relErr
			}
			outputPath := path.Join(outputDir, relPath)

			if info.IsDir() {
				wwlog.Debug("Found directory: %s", walkPath)

				if err = os.MkdirAll(outputPath, info.Mode()); err != nil {
					return fmt.Errorf("could not create directory within overlay: %w", err)
				}
				if err = util.CopyUIDGID(walkPath, outputPath); err != nil {
					return fmt.Errorf("failed setting permissions on overlay directory: %w", err)
				}

				wwlog.Debug("Created directory in overlay: %s", outputPath)

			} else if filepath.Ext(walkPath) == ".ww" {
				originalOutputPath := outputPath
				defaultOutputPath := strings.TrimSuffix(outputPath, ".ww")
				tstruct, err := InitStruct(overlayName, nodeData, allNodes)
				if err != nil {
					return fmt.Errorf("failed to initial data for %s: %w", nodeData.Id(), err)
				}
				tstruct.BuildSource = walkPath
				tstruct.HostOverlay = hostOverlay
				wwlog.Verbose("Evaluating overlay template file: %s", walkPath)

				rendered, err := RenderTemplate(walkPath, tstruct)
				if err != nil {
					return fmt.Errorf("failed to render template %s: %w", walkPath, err)
				}
				if !rendered.WriteFile {
					return nil
				}

				// Write each output file. The default slot (Name == "") is written to
				// defaultOutputPath when it is the only file. When named files are also
				// present, the default slot is skipped unless it is a symlink: content
				// before the first file() call often includes template setup (variable
				// assignments, range headers) that produces incidental whitespace, and
				// writing it as a separate file would be unexpected. A softlink() call
				// before any file() call is always intentional and must be honored.
				// Named files are always written.
				for _, f := range rendered.Files {
					var filePath string
					if f.Name == "" {
						if len(rendered.Files) > 1 && !f.IsSymlink {
							continue
						}
						filePath = defaultOutputPath
					} else if path.IsAbs(f.Name) {
						// Anchor absolute paths under outputDir so they resolve within
						// the image. For the host overlay (outputDir == "/") this is a
						// no-op and the path writes to the real host location as intended.
						filePath = filepath.Join(outputDir, f.Name)
					} else {
						filePath = path.Join(path.Dir(originalOutputPath), f.Name)
					}

					// Guard against path traversal: verify the resolved path stays
					// within outputDir before writing or creating a symlink.
					if rel, relErr := filepath.Rel(filepath.Clean(outputDir), filepath.Clean(filePath)); relErr != nil || strings.HasPrefix(rel, "..") {
						return fmt.Errorf("file() path %q escapes output directory", f.Name)
					}

					// For absolute file() paths, ensure parent directories exist.
					// This applies to both regular files and symlinks: os.Symlink
					// fails with ENOENT if the parent directory does not exist.
					if path.IsAbs(f.Name) {
						parentDir := filepath.Dir(filePath)
						sourceDirInfo, err := os.Stat(path.Dir(walkPath))
						if err != nil {
							return fmt.Errorf("could not stat source directory: %w", err)
						}
						if err := os.MkdirAll(parentDir, sourceDirInfo.Mode()); err != nil {
							return fmt.Errorf("could not create parent directory for absolute path: %w", err)
						}
					}

					if f.IsSymlink {
						skip, err := prepareSymlinkPath(filePath, f.Target, rendered.BackupFile)
						if err != nil {
							return err
						}
						if !skip {
							wwlog.Debug("Creating soft link %s -> %s", filePath, f.Target)
							if err := os.Symlink(f.Target, filePath); err != nil {
								return fmt.Errorf("could not create symlink from template: %w", err)
							}
						}
					} else {
						wwlog.Debug("Writing file %s", f.Name)
						err = CarefulWriteBuffer(filePath, f.Buffer, rendered.BackupFile, info.Mode())
						if err != nil {
							return fmt.Errorf("could not write file from template: %w", err)
						}
						err = util.CopyUIDGID(walkPath, filePath)
						if err != nil {
							return fmt.Errorf("failed setting permissions on template output file: %w", err)
						}
					}
				}
			} else if info.Mode()&os.ModeSymlink == os.ModeSymlink {
				wwlog.Debug("Found symlink %s", walkPath)
				target, err := os.Readlink(walkPath)
				if err != nil {
					return fmt.Errorf("failed reading symlink: %w", err)
				}
				if util.IsFile(outputPath) {
					backupPath := outputPath + ".wwbackup"
					if !util.IsFile(backupPath) {
						wwlog.Debug("Output file already exists: moving to backup file")
						if err = os.Rename(outputPath, backupPath); err != nil {
							return fmt.Errorf("failed renaming to backup file: %w", err)
						}
					} else {
						wwlog.Debug("%s exists, keeping the backup file", backupPath)
						if err = os.Remove(outputPath); err != nil {
							return fmt.Errorf("failed removing existing file: %w", err)
						}
					}
				}
				if err = os.Symlink(target, outputPath); err != nil {
					return fmt.Errorf("failed creating symlink: %w", err)
				}
				wwlog.Debug("Created symlink file: %s", outputPath)
			} else {
				if err := util.CopyFile(walkPath, outputPath); err != nil {
					return fmt.Errorf("could not copy file into overlay: %w", err)
				}
				wwlog.Debug("Copied overlay file: %s", outputPath)
			}

			return nil
		})
		if err != nil {
			return fmt.Errorf("failed to build overlay image directory: %w", err)
		}
	}

	return nil
}

// prepareSymlinkPath clears filePath so that a symlink to target may be created
// there, following the same wwbackup convention as CarefulWriteBuffer. It
// reports skip when the correct symlink is already in place and nothing needs
// to be done.
//
// An existing symlink is replaced outright: a symlink holds no content of its
// own, so there is nothing to preserve. A regular file is moved aside to
// filePath+".wwbackup" instead, or removed when a backup already exists or the
// template called nobackup. A directory is an error, because removing it would
// discard whatever it contains.
func prepareSymlinkPath(filePath string, target string, backupFile bool) (skip bool, err error) {
	info, err := os.Lstat(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, fmt.Errorf("failed to stat existing path at %s: %w", filePath, err)
	}

	if info.Mode()&os.ModeSymlink == os.ModeSymlink {
		existing, err := os.Readlink(filePath)
		if err != nil {
			return false, fmt.Errorf("failed reading existing symlink at %s: %w", filePath, err)
		}
		if existing == target {
			wwlog.Debug("Soft link %s -> %s already exists", filePath, target)
			return true, nil
		}
		wwlog.Debug("Soft link %s points at %s: removing to re-link to %s", filePath, existing, target)
		if err := os.Remove(filePath); err != nil {
			return false, fmt.Errorf("failed to remove existing symlink at %s: %w", filePath, err)
		}
		return false, nil
	}

	if info.IsDir() {
		return false, fmt.Errorf("refusing to replace directory %s with a symlink to %s", filePath, target)
	}

	backupPath := filePath + ".wwbackup"
	if backupFile && !util.IsFile(backupPath) {
		wwlog.Debug("Output file %s already exists: moving to backup file", filePath)
		if err := os.Rename(filePath, backupPath); err != nil {
			return false, fmt.Errorf("failed renaming %s to backup file: %w", filePath, err)
		}
		return false, nil
	}
	wwlog.Debug("Removing existing file %s in favor of a soft link", filePath)
	if err := os.Remove(filePath); err != nil {
		return false, fmt.Errorf("failed removing existing file at %s: %w", filePath, err)
	}
	return false, nil
}

// TemplateOutputPaths renders a .ww template and returns the deployed paths it
// would create, matching the path selection semantics used by BuildOverlayIndir.
func TemplateOutputPaths(templatePath string, deployedTemplatePath string, overlayName string, nodeData node.Node, allNodes []node.Node) ([]string, error) {
	deployedTemplatePath = path.Clean(deployedTemplatePath)
	defaultOutputPath := strings.TrimSuffix(deployedTemplatePath, ".ww")

	tstruct, err := InitStruct(overlayName, nodeData, allNodes)
	if err != nil {
		return nil, fmt.Errorf("failed to initial data for %s: %w", nodeData.Id(), err)
	}
	tstruct.BuildSource = templatePath

	rendered, err := RenderTemplate(templatePath, tstruct)
	if err != nil {
		return nil, fmt.Errorf("failed to render template %s: %w", templatePath, err)
	}
	if !rendered.WriteFile {
		return nil, nil
	}

	paths := make([]string, 0, len(rendered.Files))
	for _, file := range rendered.Files {
		if file.Name == "" {
			if len(rendered.Files) == 1 || file.IsSymlink {
				paths = append(paths, defaultOutputPath)
			}
		} else if path.IsAbs(file.Name) {
			paths = append(paths, path.Clean(file.Name))
		} else {
			paths = append(paths, path.Clean(path.Join(path.Dir(deployedTemplatePath), file.Name)))
		}
	}

	return paths, nil
}

/*
Writes buffer to the destination file. If wwbackup is set a wwbackup will be created.
*/
func CarefulWriteBuffer(destFile string, buffer bytes.Buffer, backupFile bool, perm fs.FileMode) (err error) {
	wwlog.Debug("Trying to careful write file (%d bytes): %s", buffer.Len(), destFile)
	parentDir := path.Dir(destFile)
	if !util.IsDir(parentDir) {
		wwlog.Debug("Creating parent directory: %s", parentDir)
		if err := os.MkdirAll(parentDir, 0o755); err != nil {
			return fmt.Errorf("failed to create parent directories for %s: %w", destFile, err)
		}
	}
	if backupFile {
		if !util.IsFile(destFile+".wwbackup") && util.IsFile(destFile) {
			err := util.CopyFile(destFile, destFile+".wwbackup")
			if err != nil {
				return fmt.Errorf("failed to create backup: %s -> %s.wwbackup %w", destFile, destFile, err)
			}
		}
	}
	w, err := os.OpenFile(destFile, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return fmt.Errorf("could not open new file for template %w", err)
	}
	defer func() {
		if cerr := w.Close(); cerr != nil && err == nil {
			err = fmt.Errorf("failed to close file %s: %w", destFile, cerr)
		}
	}()
	_, err = buffer.WriteTo(w)
	return err
}

// errAbort is returned by the abort() template function to halt template execution
// at the exact point of the call. RenderTemplate catches this sentinel and sets
// result.WriteFile = false rather than propagating it as a real error.
var errAbort = errors.New("abort")

// RenderedFile represents one output file or symlink produced by a .ww template.
// Template rendering uses a state-based multi-file writer instead of post-processing
// sentinel strings. When a .ww template calls file("name"), the fileFn closure appends
// a RenderedFile to the result and redirects the multiFileWriter to that file's buffer.
// All subsequent template output flows into that buffer until the next file() call.
// This approach is whitespace-trim safe: the old sentinel approach broke when {{- -}}
// caused adjacent file() calls to collapse onto a single line, causing the greedy regex
// to match only the last sentinel.
//
// A RenderedFile with an empty Name is the default slot. It holds all template
// output when no file() calls are made, or the content written before the first
// file() call when file() calls are present. The default slot is always present
// in Files[0]; callers are responsible for deciding how to handle it.
type RenderedFile struct {
	Name      string
	IsSymlink bool
	Target    string
	Buffer    bytes.Buffer
}

// RenderedTemplate is the complete output of rendering a .ww template file.
// Files is always initialized with a default entry (Name == "") before rendering.
// When no file() calls are present, all content goes to that entry and it is the
// only element. When file() calls are present, named entries follow the default.
// The default entry is always present in Files[0] regardless of whether its
// buffer is empty; callers decide whether to act on it (see BuildOverlayIndir).
type RenderedTemplate struct {
	WriteFile  bool
	BackupFile bool
	Files      []*RenderedFile
}

type multiFileWriter struct {
	current *bytes.Buffer // redirected by file() and softlink() closures
}

func (w *multiFileWriter) Write(p []byte) (n int, err error) {
	return w.current.Write(p)
}

// buildTemplateFuncMap constructs the template FuncMap for a .ww template.
// result and writer are the shared mutable state closed over by the stateful
// template functions (file, softlink, ImportLink, abort, nobackup). They must
// be allocated by the caller so RenderTemplate and ParseVarFields can each
// supply their own isolated state.
func buildTemplateFuncMap(fileName string, data TemplateStruct, result *RenderedTemplate, writer *multiFileWriter) template.FuncMap {
	softlinkFn := func(target string) string {
		if len(result.Files) > 0 {
			last := result.Files[len(result.Files)-1]
			last.IsSymlink = true
			last.Target = target
		}
		return ""
	}

	importlinkFn := func(lnk string) (string, error) {
		resolvedTarget, err := filepath.EvalSymlinks(lnk)
		if err != nil {
			return "", fmt.Errorf("ImportLink: failed to resolve symlink %q: %w", lnk, err)
		}
		wwlog.Debug("importing softlink pointing to: %s", resolvedTarget)
		return softlinkFn(resolvedTarget), nil
	}

	// fileFn switches the active write target; returns "" so no output is emitted.
	fileFn := func(name string) string {
		f := &RenderedFile{Name: name}
		result.Files = append(result.Files, f)
		writer.current = &f.Buffer
		return ""
	}

	incFn := func(i int) int { return i + 1 }
	decFn := func(i int) int { return i - 1 }

	ignitionFn := func() string {
		return createIgnitionJson(data.ThisNode)
	}

	abortFn := func() (string, error) {
		wwlog.Debug("abort file called in %s", fileName)
		return "", errAbort
	}

	nobackupFn := func() string {
		wwlog.Debug("not backup for %s", fileName)
		result.BackupFile = false
		return ""
	}

	funcMap := template.FuncMap{
		"Include":           templateFileInclude,
		"IncludeFrom":       templateImageFileInclude,
		"IncludeBlock":      templateFileBlock,
		"ImportLink":        importlinkFn,
		"basename":          path.Base,
		"inc":               incFn,
		"dec":               decFn,
		"file":              fileFn,
		"softlink":          softlinkFn,
		"readlink":          filepath.EvalSymlinks,
		"IgnitionJson":      ignitionFn,
		"abort":             abortFn,
		"nobackup":          nobackupFn,
		"UniqueField":       UniqueField,
		"SystemdEscape":     unit.UnitNameEscape,
		"SystemdEscapePath": unit.UnitNamePathEscape,
	}

	for key, value := range sprig.TxtFuncMap() {
		funcMap[key] = value
	}
	return funcMap
}

// RenderTemplate renders the .ww template at fileName with the provided data,
// returning a RenderedTemplate that describes all output files. The file() and
// softlink() template functions update state directly rather than emitting
// sentinel strings, so they work correctly regardless of whitespace trimming.
func RenderTemplate(fileName string, data TemplateStruct) (*RenderedTemplate, error) {
	result := &RenderedTemplate{
		WriteFile:  true,
		BackupFile: true,
		Files:      []*RenderedFile{{Name: ""}},
	}
	writer := &multiFileWriter{current: &result.Files[0].Buffer}
	funcMap := buildTemplateFuncMap(fileName, data, result, writer)

	tmpl, err := template.New(path.Base(fileName)).Option("missingkey=default").Funcs(funcMap).ParseFiles(fileName)
	if err != nil {
		return nil, fmt.Errorf("could not parse template %s: %w", fileName, err)
	}

	if err = tmpl.Execute(writer, data); err != nil {
		if errors.Is(err, errAbort) {
			// abort() halts execution at the call site; content up to that point
			// is preserved in result.Files[0].Buffer for debugging via overlay show / API.
			result.WriteFile = false
		} else {
			return nil, fmt.Errorf("could not execute template: %w", err)
		}
	}

	return result, nil
}

// RenderTemplateFile is a wrapper around RenderTemplate for callers that only
// need a single rendered buffer. It returns the default slot (Files[0].Buffer):
// all content when the template makes no file() calls, or the content written
// before the first file() call when file() calls are present. Callers that need
// named output files or symlink information should use RenderTemplate directly.
func RenderTemplateFile(fileName string, data TemplateStruct) (
	buffer bytes.Buffer, backupFile, writeFile *bool,
	err error,
) {
	rendered, renderErr := RenderTemplate(fileName, data)
	if renderErr != nil {
		err = renderErr
		return
	}
	backupFile = &rendered.BackupFile
	writeFile = &rendered.WriteFile
	buffer = rendered.Files[0].Buffer
	return
}

// Get all the files as a string slice for a given overlay
func (overlay Overlay) GetFiles() (files []string, err error) {
	err = filepath.Walk(overlay.Rootfs(), func(path string, info fs.FileInfo, err error) error {
		if util.IsFile(path) {
			files = append(files, strings.TrimPrefix(path, overlay.Rootfs()))
		}
		return nil
	})
	return
}
