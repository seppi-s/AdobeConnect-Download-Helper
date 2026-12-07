package main

import "testing"

func TestParseAdobeLink(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    LinkInfo
		wantErr bool
	}{
		{
			name: "get-player url",
			raw:  "https://meet9.myparseh.com/system/get-player?urlPath=/poufxrc7d567/",
			want: LinkInfo{
				Base:         "https://meet9.myparseh.com",
				RoomPath:     "poufxrc7d567",
				ViewLink:     "https://meet9.myparseh.com/poufxrc7d567?proto=true",
				DownloadLink: "https://meet9.myparseh.com/poufxrc7d567/output/content.zip?download=zip",
			},
		},
		{
			name: "get-player url with extra params",
			raw:  "https://example.com/system/get-player?urlPath=/pzcgmf009dyq/&foo=bar",
			want: LinkInfo{
				Base:         "https://example.com",
				RoomPath:     "pzcgmf009dyq",
				ViewLink:     "https://example.com/pzcgmf009dyq?proto=true",
				DownloadLink: "https://example.com/pzcgmf009dyq/output/content.zip?download=zip",
			},
		},
		{
			name: "already fixed direct link",
			raw:  "https://meet9.myparseh.com/poufxrc7d567?proto=true",
			want: LinkInfo{
				Base:         "https://meet9.myparseh.com",
				RoomPath:     "poufxrc7d567",
				ViewLink:     "https://meet9.myparseh.com/poufxrc7d567?proto=true",
				DownloadLink: "https://meet9.myparseh.com/poufxrc7d567/output/content.zip?download=zip",
			},
		},
		{
			name: "direct link with trailing slash and session params",
			raw:  "https://connect.labla.la/p9lhdwnhnf89/?session=breez7b98svagh3mqtkqb&html-view=false&proto=true",
			want: LinkInfo{
				Base:         "https://connect.labla.la",
				RoomPath:     "p9lhdwnhnf89",
				ViewLink:     "https://connect.labla.la/p9lhdwnhnf89?proto=true",
				DownloadLink: "https://connect.labla.la/p9lhdwnhnf89/output/content.zip?download=zip",
			},
		},
		{
			name: "nested urlPath",
			raw:  "https://example.com/system/get-player?urlPath=/foo/bar/",
			want: LinkInfo{
				Base:         "https://example.com",
				RoomPath:     "foo/bar",
				ViewLink:     "https://example.com/foo/bar?proto=true",
				DownloadLink: "https://example.com/foo/bar/output/content.zip?download=zip",
			},
		},
		{
			name:    "empty url",
			raw:     "",
			wantErr: true,
		},
		{
			name:    "no scheme",
			raw:     "meet9.myparseh.com/poufxrc7d567",
			wantErr: true,
		},
		{
			name:    "no room id",
			raw:     "https://meet9.myparseh.com/",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseAdobeLink(tt.raw)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got %+v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}
