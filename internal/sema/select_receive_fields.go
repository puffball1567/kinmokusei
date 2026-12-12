package sema

import gotypes "go/types"

// Save the last implicit pointer operand during target evaluation. Walking
// through an earlier pointer to load this operand still happens immediately.
func selectFieldPointerPath(receiver gotypes.Type, name string) []string {
	if receiver == nil {
		return nil
	}
	field, indices, _ := gotypes.LookupFieldOrMethod(receiver, true, nil, name)
	if _, ok := field.(*gotypes.Var); !ok {
		return nil
	}
	path := make([]string, 0, len(indices)-1)
	var pointerPath []string
	accessible := true
	for depth, index := range indices {
		storage := receiver.Underlying()
		if pointer, ok := storage.(*gotypes.Pointer); ok {
			pointerPath = nil
			if accessible {
				pointerPath = path
			}
			storage = pointer.Elem().Underlying()
		}
		if depth == len(indices)-1 {
			break
		}
		structure := storage.(*gotypes.Struct)
		embedded := structure.Field(index)
		accessible = accessible && (embedded.Exported() || embedded.Pkg() == nil)
		path = append(path, embedded.Name())
		receiver = embedded.Type()
	}
	return pointerPath
}
