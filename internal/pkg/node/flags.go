package node

import (
	"encoding"
	"net"
	"reflect"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"github.com/warewulf/warewulf/internal/pkg/wwtype"
)

// boolPtrFlag implements pflag.Value for *bool fields
type boolPtrFlag struct {
	ptr **bool
}

func (f *boolPtrFlag) String() string {
	if *f.ptr == nil {
		return ""
	}
	return strconv.FormatBool(**f.ptr)
}

func (f *boolPtrFlag) Set(value string) error {
	// Handle unset values
	unsetValues := []string{"unset", "delete", "undef", "--", "nil"}
	for _, unset := range unsetValues {
		if strings.ToLower(value) == unset {
			*f.ptr = nil
			return nil
		}
	}

	// Handle yes/no
	if strings.ToLower(value) == "yes" {
		v := true
		*f.ptr = &v
		return nil
	}
	if strings.ToLower(value) == "no" {
		v := false
		*f.ptr = &v
		return nil
	}

	// Parse boolean
	if val, err := strconv.ParseBool(value); err == nil {
		*f.ptr = &val
		return nil
	}

	return nil
}

func (f *boolPtrFlag) Type() string {
	return "bool"
}

// textFlag exposes a validated string field through pflag, using the same
// text decoder as nodes.conf and the field's type tag for command help.
type textFlag struct {
	field    reflect.Value
	decoder  encoding.TextUnmarshaler
	typeName string
}

func (f textFlag) String() string { return f.field.String() }
func (f textFlag) Type() string   { return f.typeName }

func (f textFlag) Set(input string) error {
	if isUnsetValue(input) {
		f.field.SetZero()
		return nil
	}
	return f.decoder.UnmarshalText([]byte(input))
}

type NodeConfDel struct {
	TagsDel     []string `lopt:"tagdel" comment:"delete tags"`
	IpmiTagsDel []string `lopt:"ipmitagdel" comment:"delete ipmi tags"`
	NetTagsDel  []string `lopt:"nettagdel" comment:"delete network tags"`
	NetDel      string   `lopt:"netdel" comment:"network to delete"`
	DiskDel     string   `lopt:"diskdel" comment:"delete the disk from the configuration"`
	PartDel     string   `lopt:"partdel" comment:"delete the partition from the configuration"`
	FsDel       string   `lopt:"fsdel" comment:"delete the fs from the configuration"`
}
type NodeConfAdd struct {
	TagsAdd     map[string]string `lopt:"tagadd" comment:"add tags"`
	IpmiTagsAdd map[string]string `lopt:"ipmitagadd" comment:"add ipmi tags"`
	NetTagsAdd  map[string]string `lopt:"nettagadd" comment:"add network tags"`
	Net         string            `lopt:"netname" comment:"network which is modified" default:"default"`
	DiskName    string            `lopt:"diskname" comment:"set diskdevice name"`
	PartName    string            `lopt:"partname" comment:"set the partition name so it can be used by a file system"`
	FsName      string            `lopt:"fsname" comment:"set the file system name which must match a partition name"`
}

/*
Create cmd line flags from the NodeConf fields. Returns a []func() where every function must be called, as the command line parser returns e.g. netip.IP objects which must be parsed
back to strings.
*/
func (nodeConf *Node) CreateFlags(baseCmd *cobra.Command) {
	recursiveCreateFlags(nodeConf, baseCmd)
}

func (profileConf *Profile) CreateFlags(baseCmd *cobra.Command) {
	recursiveCreateFlags(profileConf, baseCmd)
}

func (del *NodeConfDel) CreateDelFlags(baseCmd *cobra.Command) {
	recursiveCreateFlags(del, baseCmd)

}
func (add *NodeConfAdd) CreateAddFlags(baseCmd *cobra.Command) {
	recursiveCreateFlags(add, baseCmd)

}

func recursiveCreateFlags(obj interface{}, baseCmd *cobra.Command) {
	elemType := reflect.TypeOf(obj).Elem()
	elemVal := reflect.ValueOf(obj).Elem()

	for i := 0; i < elemVal.NumField(); i++ {
		field := elemType.Field(i)
		fieldVal := elemVal.Field(i)

		if !field.IsExported() {
			continue
		}

		if field.Tag.Get("comment") != "" {
			createFlags(baseCmd, field, &fieldVal)

		} else if field.Anonymous {
			recursiveCreateFlags(fieldVal.Addr().Interface(), baseCmd)

		} else if field.Type.Kind() == reflect.Pointer && !fieldVal.IsNil() {
			recursiveCreateFlags(fieldVal.Interface(), baseCmd)

		} else if field.Type.Kind() == reflect.Struct {
			recursiveCreateFlags(fieldVal.Addr().Interface(), baseCmd)

		} else if field.Type.Kind() == reflect.Map {
			switch field.Type.Elem().Kind() {
			case reflect.String, reflect.Interface:
				continue
			case reflect.Pointer, reflect.Slice, reflect.Map:
				// Map fields need a concrete entry to recurse into so sub-field flags can be
				// registered. If the map is empty, create a synthetic "UNDEF" entry for this
				// purpose. "UNDEF" is never a valid user-supplied key and is stripped out
				// before any changes are persisted.
				key := reflect.ValueOf("UNDEF")
				if fieldVal.Len() == 0 {
					if fieldVal.IsNil() {
						fieldVal.Set(reflect.MakeMap(field.Type))
					}
					newPtr := reflect.New(field.Type.Elem().Elem())
					fieldVal.SetMapIndex(key, newPtr)
				} else {
					key = fieldVal.MapKeys()[0]
				}
				recursiveCreateFlags(fieldVal.MapIndex(key).Interface(), baseCmd)
			}
		}
	}
}

/*
Helper function to create the different PersistentFlags() for different types.
*/
func createFlags(baseCmd *cobra.Command,
	myType reflect.StructField, myVal *reflect.Value) {
	var wwbool wwtype.WWbool
	if myType.Tag.Get("lopt") != "" {
		if myType.Type == reflect.TypeOf("") {
			ptr := myVal.Addr().Interface().(*string)
			if myType.Tag.Get("sopt") != "" {
				baseCmd.PersistentFlags().StringVarP(ptr,
					myType.Tag.Get("lopt"),
					myType.Tag.Get("sopt"),
					myType.Tag.Get("default"),
					myType.Tag.Get("comment"))
			} else {
				baseCmd.PersistentFlags().StringVar(ptr,
					myType.Tag.Get("lopt"),
					myType.Tag.Get("default"),
					myType.Tag.Get("comment"))
			}

		} else if myType.Type == reflect.TypeOf([]string{}) {
			ptr := myVal.Addr().Interface().(*[]string)
			if myType.Tag.Get("sopt") != "" {
				baseCmd.PersistentFlags().StringSliceVarP(ptr,
					myType.Tag.Get("lopt"),
					myType.Tag.Get("sopt"),
					[]string{},
					myType.Tag.Get("comment"))
			} else {
				baseCmd.PersistentFlags().StringSliceVar(ptr,
					myType.Tag.Get("lopt"),
					[]string{},
					myType.Tag.Get("comment"))

			}
		} else if myType.Type == reflect.TypeOf(map[string]string{}) {
			ptr := myVal.Addr().Interface().(*map[string]string)
			if myType.Tag.Get("sopt") != "" {
				baseCmd.PersistentFlags().StringToStringVarP(ptr,
					myType.Tag.Get("lopt"),
					myType.Tag.Get("sopt"),
					map[string]string{}, // empty default!
					myType.Tag.Get("comment"))
			} else {
				baseCmd.PersistentFlags().StringToStringVar(ptr,
					myType.Tag.Get("lopt"),
					map[string]string{}, // empty default!
					myType.Tag.Get("comment"))
			}
		} else if myType.Type == reflect.TypeOf(true) {
			ptr := myVal.Addr().Interface().(*bool)
			if myType.Tag.Get("sopt") != "" {
				baseCmd.PersistentFlags().BoolVarP(ptr,
					myType.Tag.Get("lopt"),
					myType.Tag.Get("sopt"),
					false, // empty default!
					myType.Tag.Get("comment"))
			} else {
				baseCmd.PersistentFlags().BoolVar(ptr,
					myType.Tag.Get("lopt"),
					false, // empty default!
					myType.Tag.Get("comment"))
			}
		} else if myType.Type == reflect.TypeOf(net.IP{}) {
			ptr := myVal.Addr().Interface().(*net.IP)
			if myType.Tag.Get("sopt") != "" {
				baseCmd.PersistentFlags().IPVarP(ptr,
					myType.Tag.Get("lopt"),
					myType.Tag.Get("sopt"),
					net.IP{}, // empty default!
					myType.Tag.Get("comment"))
			} else {
				baseCmd.PersistentFlags().IPVar(ptr,
					myType.Tag.Get("lopt"),
					net.IP{}, // empty default!
					myType.Tag.Get("comment"))
			}
		} else if myType.Type == reflect.TypeOf((*bool)(nil)) {
			// Handle *bool type for nullable booleans
			ptr := myVal.Addr().Interface().(**bool)
			if myType.Tag.Get("sopt") != "" {
				baseCmd.PersistentFlags().VarP(&boolPtrFlag{ptr: ptr},
					myType.Tag.Get("lopt"),
					myType.Tag.Get("sopt"),
					myType.Tag.Get("comment"))
				baseCmd.Flag(myType.Tag.Get("lopt")).NoOptDefVal = "true"
			} else {
				baseCmd.PersistentFlags().Var(&boolPtrFlag{ptr: ptr},
					myType.Tag.Get("lopt"),
					myType.Tag.Get("comment"))
				baseCmd.Flag(myType.Tag.Get("lopt")).NoOptDefVal = "true"
			}
		} else if myType.Type == reflect.TypeOf(wwbool) {
			ptr := myVal.Addr().Interface().(*wwtype.WWbool)
			if myType.Tag.Get("sopt") != "" {
				baseCmd.PersistentFlags().VarP(ptr,
					myType.Tag.Get("lopt"),
					myType.Tag.Get("sopt"),
					myType.Tag.Get("comment"))
				baseCmd.Flag(myType.Tag.Get("lopt")).NoOptDefVal = "true"
			} else {
				baseCmd.PersistentFlags().Var(ptr,
					myType.Tag.Get("lopt"),
					myType.Tag.Get("comment"))
				baseCmd.Flag(myType.Tag.Get("lopt")).NoOptDefVal = "true"
			}
		} else if decoder, ok := myVal.Addr().Interface().(encoding.TextUnmarshaler); ok && myVal.Kind() == reflect.String {
			flag := textFlag{field: *myVal, decoder: decoder, typeName: myType.Tag.Get("type")}
			baseCmd.PersistentFlags().VarP(flag, myType.Tag.Get("lopt"), myType.Tag.Get("sopt"), myType.Tag.Get("comment"))
		}
	}
}

/*
CreateUnsetFlags creates boolean flags for unsetting fields.
Returns a map from flag name to *bool (whether the flag was set by the user)
and a map from flag name to required scope (values: "disk", "disk,part", "fs").
Fields with no scope restriction have no entry in the scope map.
The scope values are read directly from the "scope" struct tag on each field.
*/
func (nodeConf *Node) CreateUnsetFlags(baseCmd *cobra.Command) (map[string]*bool, map[string]string) {
	unsetMap := make(map[string]*bool)
	scopeMap := make(map[string]string)
	recursiveCreateUnsetFlags(nodeConf, baseCmd, unsetMap, scopeMap)
	return unsetMap, scopeMap
}

func (profileConf *Profile) CreateUnsetFlags(baseCmd *cobra.Command) (map[string]*bool, map[string]string) {
	unsetMap := make(map[string]*bool)
	scopeMap := make(map[string]string)
	recursiveCreateUnsetFlags(profileConf, baseCmd, unsetMap, scopeMap)
	return unsetMap, scopeMap
}

func recursiveCreateUnsetFlags(obj interface{}, baseCmd *cobra.Command, unsetMap map[string]*bool, scopeMap map[string]string) {
	elemType := reflect.TypeOf(obj).Elem()
	elemVal := reflect.ValueOf(obj).Elem()

	for i := 0; i < elemVal.NumField(); i++ {
		field := elemType.Field(i)
		fieldVal := elemVal.Field(i)

		if !field.IsExported() {
			continue
		}

		if field.Tag.Get("comment") != "" {
			createUnsetFlag(baseCmd, field, unsetMap, scopeMap)
		} else if field.Anonymous {
			recursiveCreateUnsetFlags(fieldVal.Addr().Interface(), baseCmd, unsetMap, scopeMap)
		} else if field.Type.Kind() == reflect.Pointer && !fieldVal.IsNil() {
			recursiveCreateUnsetFlags(fieldVal.Interface(), baseCmd, unsetMap, scopeMap)
		} else if field.Type.Kind() == reflect.Struct {
			recursiveCreateUnsetFlags(fieldVal.Addr().Interface(), baseCmd, unsetMap, scopeMap)
		} else if field.Type.Kind() == reflect.Map {
			switch field.Type.Elem().Kind() {
			case reflect.String, reflect.Interface:
				continue
			case reflect.Pointer, reflect.Slice, reflect.Map:
				// Map fields need a concrete entry to recurse into so sub-field flags can be
				// registered. If the map is empty, create a synthetic "UNDEF" entry for this
				// purpose. "UNDEF" is never a valid user-supplied key and is stripped out
				// before any changes are persisted.
				key := reflect.ValueOf("UNDEF")
				if fieldVal.Len() == 0 {
					if fieldVal.IsNil() {
						fieldVal.Set(reflect.MakeMap(field.Type))
					}
					newPtr := reflect.New(field.Type.Elem().Elem())
					fieldVal.SetMapIndex(key, newPtr)
				} else {
					key = fieldVal.MapKeys()[0]
				}
				recursiveCreateUnsetFlags(fieldVal.MapIndex(key).Interface(), baseCmd, unsetMap, scopeMap)
			}
		}
	}
}

func createUnsetFlag(baseCmd *cobra.Command, myType reflect.StructField, unsetMap map[string]*bool, scopeMap map[string]string) {
	if myType.Tag.Get("lopt") != "" {
		flagName := myType.Tag.Get("lopt")
		shortOpt := myType.Tag.Get("sopt")

		boolPtr := new(bool)
		unsetMap[flagName] = boolPtr

		if scope := myType.Tag.Get("scope"); scope != "" {
			scopeMap[flagName] = scope
		}

		comment := myType.Tag.Get("comment")
		if shortOpt != "" {
			baseCmd.PersistentFlags().BoolVarP(boolPtr, flagName, shortOpt, false, comment)
		} else {
			baseCmd.PersistentFlags().BoolVar(boolPtr, flagName, false, comment)
		}
	}
}
