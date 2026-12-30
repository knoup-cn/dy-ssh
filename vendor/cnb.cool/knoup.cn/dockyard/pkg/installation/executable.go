package installation

import (
	"debug/elf"
	"debug/macho"
	"debug/pe"
	"fmt"
	"os"
	"runtime"
)

func validateExecutable(filename string) error {
	file, err := os.Open(filename)
	if err != nil {
		return err
	}
	defer file.Close()
	magic := make([]byte, 4)
	n, _ := file.Read(magic)
	if n < 2 {
		return fmt.Errorf("启动文件无效")
	}
	switch {
	case n >= 4 && string(magic) == "\x7fELF":
		binary, err := elf.Open(filename)
		if err != nil {
			return err
		}
		defer binary.Close()
		arch := ""
		switch binary.Machine {
		case elf.EM_X86_64:
			arch = "amd64"
		case elf.EM_AARCH64:
			arch = "arm64"
		case elf.EM_386:
			arch = "386"
		case elf.EM_ARM:
			arch = "arm"
		}
		if runtime.GOOS != "linux" || arch != runtime.GOARCH {
			return fmt.Errorf("启动程序与当前系统架构不兼容")
		}
	case string(magic[:2]) == "MZ":
		binary, err := pe.Open(filename)
		if err != nil {
			return err
		}
		defer binary.Close()
		arch := ""
		switch binary.Machine {
		case pe.IMAGE_FILE_MACHINE_AMD64:
			arch = "amd64"
		case pe.IMAGE_FILE_MACHINE_ARM64:
			arch = "arm64"
		case pe.IMAGE_FILE_MACHINE_I386:
			arch = "386"
		}
		if runtime.GOOS != "windows" || arch != runtime.GOARCH {
			return fmt.Errorf("启动程序与当前系统架构不兼容")
		}
	case string(magic[:2]) == "#!":
		if runtime.GOOS == "windows" {
			return fmt.Errorf("Windows 应用包需要 Windows 启动程序")
		}
	default:
		binary, err := macho.Open(filename)
		if err != nil {
			return fmt.Errorf("不支持的启动文件格式")
		}
		defer binary.Close()
		arch := ""
		switch binary.Cpu {
		case macho.CpuAmd64:
			arch = "amd64"
		case macho.CpuArm64:
			arch = "arm64"
		}
		if runtime.GOOS != "darwin" || arch != runtime.GOARCH {
			return fmt.Errorf("启动程序与当前系统架构不兼容")
		}
	}
	return nil
}
