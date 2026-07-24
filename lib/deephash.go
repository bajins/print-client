// 文件名: deephash.go
// 包名: lib
// 描述: 本文件实现深度哈希功能，将任意 Go 值的内部数据写入 hash.Hash 接口，
//
//	支持基本类型、复合类型和指针（单层解引用），递归指针引用将触发 panic。
package lib

import (
	"encoding/binary"
	"fmt"
	"hash"
	"io"
	"reflect"
	"sort"
)

// DeepHash 将对象的值写入哈希器 h。
// 结构体成员名被忽略，仅写入值；Map 的键和值均写入；Slice 的索引和值均写入；
// 指针被解引用一次；递归指针引用将触发 panic。
// 参数:
//   - data: 需要哈希的数据对象
//   - h: 哈希写入器
func DeepHash(data interface{}, h hash.Hash) {
	visited := map[uintptr]struct{}{}
	deepHash(h, reflect.ValueOf(data), visited)
}

// binWrite 将数据以大端序写入哈希器。
// 参数:
//   - h: 哈希写入器
//   - d: 需要写入的数据
func binWrite(h hash.Hash, d interface{}) {
	binary.Write(h, binary.BigEndian, d)
}

// sortableValues 是可排序的 reflect.Value 切片，用于对 Map 键进行排序。
type sortableValues []reflect.Value

func (sv sortableValues) Len() int      { return len(sv) }
func (sv sortableValues) Swap(i, j int) { sv[i], sv[j] = sv[j], sv[i] }
func (sv sortableValues) Less(i, j int) bool {
	switch sv[i].Kind() {
	case reflect.Bool:
		return sv[i].Bool() == false && sv[j].Bool() == true
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return sv[i].Int() < sv[i].Int()
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return sv[i].Uint() < sv[i].Uint()
	case reflect.Float32, reflect.Float64:
		return sv[i].Float() < sv[i].Float()
	case reflect.String:
		return sv[i].String() < sv[j].String()
	case reflect.Ptr:
		return sv[i].Pointer() < sv[i].Pointer()
	default:
		panic(fmt.Sprintf("无法比较类型 %s", sv[i].Kind().String()))
	}
}

// deepHash 递归地将反射值写入哈希器。
// 参数:
//   - h: 哈希写入器
//   - v: 反射值
//   - visited: 已访问的指针地址集合，用于检测递归引用
func deepHash(h hash.Hash, v reflect.Value, visited map[uintptr]struct{}) {
	switch v.Kind() {
	case reflect.Invalid:
		h.Write([]byte{0})
	case reflect.Bool:
		if v.Bool() {
			binWrite(h, uint8(1))
		} else {
			binWrite(h, uint8(0))
		}
	case reflect.Int:
		binWrite(h, int(v.Int()))
	case reflect.Int8:
		binWrite(h, int8(v.Int()))
	case reflect.Int16:
		binWrite(h, int16(v.Int()))
	case reflect.Int32:
		binWrite(h, int32(v.Int()))
	case reflect.Int64:
		binWrite(h, int64(v.Int()))
	case reflect.Uint:
		binWrite(h, uint(v.Uint()))
	case reflect.Uint8:
		binWrite(h, uint8(v.Uint()))
	case reflect.Uint16:
		binWrite(h, uint16(v.Uint()))
	case reflect.Uint32:
		binWrite(h, uint32(v.Uint()))
	case reflect.Uint64:
		binWrite(h, uint64(v.Uint()))
	case reflect.Float32:
		binWrite(h, float32(v.Float()))
	case reflect.Float64:
		binWrite(h, float64(v.Float()))
	case reflect.Complex64:
		binWrite(h, float32(real(v.Complex())))
		binWrite(h, float32(imag(v.Complex())))
	case reflect.Complex128:
		binWrite(h, float64(real(v.Complex())))
		binWrite(h, float64(imag(v.Complex())))
	case reflect.Map:
		// 对 Map 键排序后依次写入键和值
		keys := make(sortableValues, 0, v.Len())
		for _, key := range v.MapKeys() {
			keys = append(keys, key)
		}
		sort.Sort(keys)
		for _, key := range keys {
			io.WriteString(h, key.String())
			deepHash(h, v.MapIndex(key), visited)
		}
	case reflect.Ptr:
		if _, exists := visited[v.Pointer()]; exists {
			// 检测到递归指针引用，触发 panic
			panic("无法哈希递归结构")
		} else {
			visited[v.Pointer()] = struct{}{}
			deepHash(h, v.Elem(), visited)
			delete(visited, v.Pointer())
		}
	case reflect.Slice, reflect.Array:
		// 依次写入索引和元素值
		for i, l := 0, v.Len(); i < l; i++ {
			binWrite(h, i)
			deepHash(h, v.Index(i), visited)
		}
	case reflect.String:
		io.WriteString(h, v.String())
	case reflect.Struct:
		// 依次写入字段名和字段值
		for i, n := 0, v.NumField(); i < n; i++ {
			io.WriteString(h, v.Type().Field(i).Name)
			deepHash(h, v.Field(i), visited)
		}
	default:
		message := fmt.Sprintf("DeepHash 未实现 '%s' 类型", v.Kind().String())
		panic(message)
	}
}
