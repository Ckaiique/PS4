package installer

import (
	"os"
	"testing"
)

func TestReadPkgInfo(t *testing.T) {
	cases := []struct {
		name         string
		path         string
		friendlyName string
		contentID    string
		pkgType      string
		packageSize  int64
		wantIcon     bool
	}{
		{
			name:         "KST - Alvo (PKG real)",
			path:         `D:\ps4\games\IV0000-KSTT00001_00-ALVODETESTE00000.pkg`,
			friendlyName: "KST - Alvo",
			contentID:    "IV0000-KSTT00001_00-ALVODETESTE00000",
			pkgType:      "PS4GD",
			packageSize:  6619136,
			wantIcon:     true,
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			if _, err := os.Stat(tc.path); os.IsNotExist(err) {
				t.Skipf("arquivo de teste nao existe: %s", tc.path)
			}

			info, err := ReadPkgInfo(tc.path)
			if err != nil {
				t.Fatalf("ReadPkgInfo(%q) retornou erro: %v", tc.path, err)
			}

			if info.URL != "" {
				t.Errorf("URL deveria vir vazia; veio %q", info.URL)
			}
			if info.FriendlyName != tc.friendlyName {
				t.Errorf("FriendlyName = %q, esperado %q", info.FriendlyName, tc.friendlyName)
			}
			if info.ContentID != tc.contentID {
				t.Errorf("ContentID = %q, esperado %q", info.ContentID, tc.contentID)
			}
			if info.PkgType != tc.pkgType {
				t.Errorf("PkgType = %q, esperado %q", info.PkgType, tc.pkgType)
			}
			if info.PackageSize != tc.packageSize {
				t.Errorf("PackageSize = %d, esperado %d", info.PackageSize, tc.packageSize)
			}

			if tc.wantIcon {
				if len(info.IconData) == 0 {
					t.Fatalf("IconData vazio; esperava um PNG")
				}
				if len(info.IconData) < 4 ||
					info.IconData[0] != 0x89 || info.IconData[1] != 0x50 ||
					info.IconData[2] != 0x4E || info.IconData[3] != 0x47 {
					t.Errorf("IconData nao comeca com magic PNG; primeiros bytes = % X",
						info.IconData[:min(8, len(info.IconData))])
				}
			}
		})
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
