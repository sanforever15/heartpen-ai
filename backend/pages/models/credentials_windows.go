package models

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

// 对应系统的 CREDENTIALW 结构。恢复备份后凭据仍与原接收地址绑定。
type modelCredential struct {
	Flags, Type             uint32
	Target, Comment         *uint16
	Written                 windows.Filetime
	Size                    uint32
	Blob                    *byte
	Persist, Count          uint32
	Attributes, Alias, User *uint16
}

var winCred = windows.NewLazySystemDLL("advapi32.dll")

func credentialTarget(p Provider) *uint16 {
	name, _ := windows.UTF16PtrFromString(fmt.Sprintf("HeartPenAI/%x", sha256.Sum256([]byte(p.ID+"\x00"+p.URL))))
	return name
}

func WriteModelSecret(p Provider, key string) error {
	blob := []byte(key)
	c := modelCredential{Type: 1, Target: credentialTarget(p), Persist: 2, Size: uint32(len(blob)), Blob: unsafe.SliceData(blob)}
	ok, _, _ := winCred.NewProc("CredWriteW").Call(uintptr(unsafe.Pointer(&c)), 0)
	if ok == 0 {
		return errors.New("无法写入 Windows 凭据管理器")
	}
	return nil
}

func ReadModelSecret(p Provider) (string, error) {
	var c *modelCredential
	ok, _, _ := winCred.NewProc("CredReadW").Call(uintptr(unsafe.Pointer(credentialTarget(p))), 1, 0, uintptr(unsafe.Pointer(&c)))
	if ok == 0 {
		return "", errors.New("凭据不可用，请重新填写 API 密钥")
	}
	defer winCred.NewProc("CredFree").Call(uintptr(unsafe.Pointer(c)))
	return string(unsafe.Slice(c.Blob, c.Size)), nil
}

func DeleteModelSecret(p Provider) {
	winCred.NewProc("CredDeleteW").Call(uintptr(unsafe.Pointer(credentialTarget(p))), 1, 0)
}
