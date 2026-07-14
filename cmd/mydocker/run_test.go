package main

import (
	"reflect"
	"testing"
)

func TestParseArgs(t *testing.T) {
	tests := []struct {
		name    string
		argv    []string
		want    *RunConfig
		wantErr bool
	}{
		{
			name: "일반 실행 = mydocker run echo hello",
			argv: []string{"echo", "hello"},
			want: &RunConfig{Opts: RunOpts{Detached: false}, Command: "echo", Args: []string{"hello"}},
		},
		{
			name: "-d 옵션 정상 실행 = mydocker run -d echo hello",
			argv: []string{"-d", "echo", "hello"},
			want: &RunConfig{Opts: RunOpts{Detached: true}, Command: "echo", Args: []string{"hello"}},
		},
		{
			name: "--detach 정상 실행 = mydocker run --detach echo hello",
			argv: []string{"--detach", "echo", "hello"},
			want: &RunConfig{Opts: RunOpts{Detached: true}, Command: "echo", Args: []string{"hello"}},
		},
		{
			name: "--name 옵션으로 이름 설정 = mydocker run --name lab echo hello hi",
			argv: []string{"--name", "lab", "echo", "hello", "hi"},
			want: &RunConfig{Opts: RunOpts{Detached: false, Name: "lab"}, Command: "echo", Args: []string{"hello", "hi"}},
		},
		{
			name: "-d, --name 옵션 모두 적용 = mydocker run -d --name lab echo hello",
			argv: []string{"-d", "--name", "lab", "echo", "hello"},
			want: &RunConfig{Opts: RunOpts{Detached: true, Name: "lab"}, Command: "echo", Args: []string{"hello"}},
		},
		{
			name: "--rootfs 옵션으로 루트 지정 = mydocker run --rootfs /tmp/alpine sh",
			argv: []string{"--rootfs", "/tmp/alpine", "sh"},
			want: &RunConfig{Opts: RunOpts{Rootfs: "/tmp/alpine"}, Command: "sh", Args: []string{}},
		},
		{
			name:    "인자 없음 = mydocker run",
			argv:    []string{},
			wantErr: true,
		},
		{
			name:    "-d 옵션 + 인자 없음 = mydocker run -d",
			argv:    []string{"-d"},
			wantErr: true,
		},
		{
			name:    "--name 옵션의 인자가 없음 = mydocker run --name",
			argv:    []string{"--name"},
			wantErr: true,
		},
		{
			name:    "--rootfs 옵션의 인자가 없음 = mydocker run --rootfs",
			argv:    []string{"--rootfs"},
			wantErr: true,
		},
		{
			name:    "mydocker run -d --name lab",
			argv:    []string{"-d", "--name", "lab"},
			wantErr: true,
		},
		{
			name:    "지원하지 않는 옵션 = mydocker run --notsupport echo hello",
			argv:    []string{"--notsupport", "echo", "hello"},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseArgs(tt.argv)

			if (err != nil) != tt.wantErr {
				t.Fatalf("에러 여부 = %v, 기대 = %v (err: %v)", err != nil, tt.wantErr, err)
			}
			if tt.wantErr {
				return
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}
