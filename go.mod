module beanstack

go 1.27.5

require (
	codeberg.org/gwenya/go-fanout v0.1.0
	connectrpc.com/connect v1.21.1
	connectrpc.com/grpcreflect v1.3.1
	connectrpc.com/otelconnect v0.12.0
	github.com/The127/go-clock v1.0.0
	github.com/The127/go-random v1.0.0
	github.com/The127/ioc v0.0.0-20251124105415-a35b24e25859
	github.com/The127/mediatr v0.0.0-20260429175653-0d3222bf1354
	github.com/avast/retry-go v3.0.0+incompatible
	github.com/c9s/goprocinfo v0.0.0-20210130143923-c95fcf8c64a8
	github.com/ceph/go-ceph v0.43.0
	github.com/cilium/ebpf v0.22.0
	github.com/coreos/go-systemd/v22 v22.8.0
	github.com/dustin/go-humanize v1.1.0
	github.com/godbus/dbus/v5 v5.2.4
	github.com/google/nftables v0.3.0
	github.com/google/uuid v1.6.0
	github.com/gwenya/qemu-driver v0.0.0-20260827221804-ab05f400b1fb
	github.com/huandu/go-sqlbuilder v1.47.3
	github.com/insomniacslk/dhcp v0.0.0-20260728151720-c308df0fdcef
	github.com/jaypipes/pcidb v1.1.1
	github.com/jedib0t/go-pretty/v6 v6.9.4
	github.com/knadh/koanf/maps v0.1.3
	github.com/knadh/koanf/parsers/yaml v1.1.1
	github.com/knadh/koanf/providers/env/v2 v2.0.2
	github.com/knadh/koanf/providers/file v1.2.1
	github.com/knadh/koanf/v2 v2.4.1
	github.com/mattn/go-sqlite3 v1.14.53
	github.com/mdlayher/ndp v1.1.0
	github.com/mdlayher/sdnotify v1.0.0
	github.com/mdlayher/vsock v1.4.0
	github.com/miekg/dns v1.1.74
	github.com/nats-io/nats.go v1.56.0
	github.com/onsi/ginkgo/v2 v2.39.1
	github.com/onsi/gomega v1.47.1
	github.com/opencontainers/go-digest v1.0.0
	github.com/opencontainers/image-spec v1.1.1
	github.com/opencontainers/runtime-spec v1.3.0
	github.com/rqlite/rqlite-go-http v0.0.0-20251121133644-2cd6b123bd56
	github.com/rubenv/sql-migrate v1.8.1
	github.com/schollz/progressbar/v3 v3.19.1
	github.com/stretchr/testify v1.12.1
	github.com/the127/go-cloud-hypervisor-client v0.53.1
	github.com/urfave/cli/v3 v3.16.0
	github.com/vishvananda/netlink v1.3.1
	github.com/vishvananda/netns v0.0.5
	go.opentelemetry.io/contrib/exporters/autoexport v0.73.0
	go.opentelemetry.io/contrib/propagators/autoprop v0.73.0
	go.opentelemetry.io/otel v1.48.0
	go.opentelemetry.io/otel/sdk v1.48.0
	go.opentelemetry.io/otel/sdk/metric v1.48.0
	go.opentelemetry.io/otel/trace v1.48.0
	go.uber.org/zap v1.28.0
	golang.org/x/crypto v0.61.0
	golang.org/x/net v0.65.0
	golang.org/x/sys v0.51.0
	golang.org/x/term v0.49.0
	google.golang.org/genproto/googleapis/rpc v0.0.0-20261202194610-22e8acf14972
	google.golang.org/protobuf v1.36.12
	gopkg.in/yaml.v3 v3.0.1
)

ignore (
	./build
	./documentation
	./mkosi
	./terraform
	/systemd
)

require (
	connectrpc.com/connect/v2 v2.0.0 // indirect
	github.com/MakeNowJust/heredoc v1.0.0 // indirect
	github.com/Masterminds/semver/v3 v3.5.0 // indirect
	github.com/arch-go/arch-go/v2 v2.1.2 // indirect
	github.com/aymanbagabas/go-udiff v0.4.2 // indirect
	github.com/beorn7/perks v1.0.1 // indirect
	github.com/bluekeyes/go-gitdiff v0.9.0 // indirect
	github.com/cenkalti/backoff/v7 v7.0.3 // indirect
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/digitalocean/go-libvirt v0.0.0-20220804181439-8648fbde413e // indirect
	github.com/digitalocean/go-qemu v0.0.0-20250212194115-ee9b0668d242 // indirect
	github.com/fatih/color v1.19.0 // indirect
	github.com/fsnotify/fsnotify v1.9.0 // indirect
	github.com/go-gorp/gorp/v3 v3.1.0 // indirect
	github.com/go-gremlins/gremlins v0.9.2 // indirect
	github.com/go-logr/logr v1.4.4 // indirect
	github.com/go-logr/stdr v1.2.2 // indirect
	github.com/go-task/slim-sprig/v3 v3.0.0 // indirect
	github.com/go-viper/mapstructure/v2 v2.4.0 // indirect
	github.com/google/go-cmp v0.7.0 // indirect
	github.com/google/pprof v0.0.0-20261211224611-a146631e369a // indirect
	github.com/grpc-ecosystem/grpc-gateway/v2 v2.34.0 // indirect
	github.com/hako/durafmt v0.0.0-20210608085754-5c1018a4e16b // indirect
	github.com/huandu/go-clone v1.7.3 // indirect
	github.com/huandu/xstrings v1.5.0 // indirect
	github.com/inconshreveable/mousetrap v1.1.0 // indirect
	github.com/josharian/native v1.1.0 // indirect
	github.com/kdomanski/iso9660 v0.4.0 // indirect
	github.com/klauspost/compress v1.20.1 // indirect
	github.com/mattn/go-colorable v0.1.14 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/mattn/go-runewidth v0.0.16 // indirect
	github.com/mdlayher/netlink v1.7.3-0.20250113171957-fbb4dce95f42 // indirect
	github.com/mdlayher/packet v1.1.2 // indirect
	github.com/mdlayher/socket v0.8.0 // indirect
	github.com/mitchellh/colorstring v0.0.0-20190213212951-d06e56a500db // indirect
	github.com/mitchellh/copystructure v1.2.0 // indirect
	github.com/mitchellh/go-homedir v1.1.0 // indirect
	github.com/mitchellh/reflectwalk v1.0.2 // indirect
	github.com/munnerz/goautoneg v0.0.0-20191010083416-a7dc8b61c822 // indirect
	github.com/nats-io/nkeys v0.4.16 // indirect
	github.com/nats-io/nuid v1.0.1 // indirect
	github.com/pandatix/go-abnf v0.5.5 // indirect
	github.com/pelletier/go-toml/v2 v2.2.4 // indirect
	github.com/pierrec/lz4/v4 v4.1.14 // indirect
	github.com/prometheus/client_golang v1.25.0 // indirect
	github.com/prometheus/client_model v0.6.3 // indirect
	github.com/prometheus/common v0.74.0 // indirect
	github.com/prometheus/otlptranslator v1.0.0 // indirect
	github.com/prometheus/procfs v0.23.0 // indirect
	github.com/rivo/uniseg v0.4.7 // indirect
	github.com/sagikazarmark/locafero v0.12.0 // indirect
	github.com/spf13/afero v1.15.0 // indirect
	github.com/spf13/cast v1.10.0 // indirect
	github.com/spf13/cobra v1.10.2 // indirect
	github.com/spf13/pflag v1.1.0 // indirect
	github.com/spf13/viper v1.21.0 // indirect
	github.com/subosito/gotenv v1.6.0 // indirect
	github.com/u-root/uio v0.0.0-20230220225925-ffce2a382923 // indirect
	go.opentelemetry.io/auto/sdk v1.2.2 // indirect
	go.opentelemetry.io/contrib/bridges/prometheus v0.73.0 // indirect
	go.opentelemetry.io/contrib/propagators/aws v1.48.0 // indirect
	go.opentelemetry.io/contrib/propagators/b3 v1.48.0 // indirect
	go.opentelemetry.io/contrib/propagators/jaeger v1.48.0 // indirect
	go.opentelemetry.io/contrib/propagators/ot v1.48.0 // indirect
	go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc v0.24.0 // indirect
	go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp v0.24.0 // indirect
	go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc v1.48.0 // indirect
	go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp v1.48.0 // indirect
	go.opentelemetry.io/otel/exporters/otlp/otlptrace v1.48.0 // indirect
	go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc v1.48.0 // indirect
	go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp v1.48.0 // indirect
	go.opentelemetry.io/otel/exporters/prometheus v0.70.0 // indirect
	go.opentelemetry.io/otel/exporters/stdout/stdoutlog v1.48.0 // indirect
	go.opentelemetry.io/otel/exporters/stdout/stdoutmetric v1.48.0 // indirect
	go.opentelemetry.io/otel/exporters/stdout/stdouttrace v1.48.0 // indirect
	go.opentelemetry.io/otel/log v1.48.0 // indirect
	go.opentelemetry.io/otel/metric v1.48.0 // indirect
	go.opentelemetry.io/otel/sdk/log v1.48.0 // indirect
	go.opentelemetry.io/proto/otlp v1.11.1 // indirect
	go.opentelemetry.io/proto/slim/otlp v1.11.1 // indirect
	go.uber.org/multierr v1.11.0 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
	golang.org/x/mod v0.44.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/text v0.45.0 // indirect
	golang.org/x/tools v0.54.0 // indirect
	google.golang.org/genproto/googleapis/api v0.0.0-20261202194610-22e8acf14972 // indirect
	google.golang.org/grpc v1.85.0 // indirect
)

replace github.com/rqlite/rqlite-go-http => github.com/the127/rqlite-go-http v0.0.0-20251202004948-3df50cd85682

tool (
	github.com/arch-go/arch-go/v2
	github.com/cilium/ebpf/cmd/bpf2go
	github.com/go-gremlins/gremlins/cmd/gremlins
)
