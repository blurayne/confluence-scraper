module github.com/blurayne/confluence-dumper

go 1.23.4

replace github.com/blurayne/confluence-dumper/cmd => ./cmd

replace github.com/blurayne/confluence-dumper/internal/api => ./internal/api

replace github.com/blurayne/confluence-dumper/internal/config => ./internal/config

replace github.com/blurayne/confluence-dumper/internal/integrity => ./internal/integrity

replace github.com/blurayne/confluence-dumper/internal/pdf => ./internal/pdf

replace github.com/blurayne/confluence-dumper/internal/playwright => ./internal/playwright

replace github.com/blurayne/confluence-dumper/internal/processor => ./internal/processor

replace github.com/blurayne/confluence-dumper/internal/toc => ./internal/toc

replace github.com/blurayne/confluence-dumper/internal/types => ./internal/types

require (
	github.com/JohannesKaufmann/html-to-markdown/v2 v2.2.2
	github.com/cenkalti/backoff/v4 v4.3.0
	github.com/gosimple/slug v1.15.0
	github.com/playwright-community/playwright-go v0.4901.0
	github.com/spf13/cobra v1.10.1
	github.com/spf13/viper v1.21.0
	golang.org/x/sync v0.16.0
	golang.org/x/time v0.9.0
)

require (
	github.com/JohannesKaufmann/dom v0.2.0 // indirect
	github.com/deckarep/golang-set/v2 v2.6.0 // indirect
	github.com/fsnotify/fsnotify v1.9.0 // indirect
	github.com/go-jose/go-jose/v3 v3.0.3 // indirect
	github.com/go-stack/stack v1.8.1 // indirect
	github.com/go-viper/mapstructure/v2 v2.4.0 // indirect
	github.com/gosimple/unidecode v1.0.1 // indirect
	github.com/inconshreveable/mousetrap v1.1.0 // indirect
	github.com/pelletier/go-toml/v2 v2.2.4 // indirect
	github.com/sagikazarmark/locafero v0.11.0 // indirect
	github.com/sourcegraph/conc v0.3.1-0.20240121214520-5f936abd7ae8 // indirect
	github.com/spf13/afero v1.15.0 // indirect
	github.com/spf13/cast v1.10.0 // indirect
	github.com/spf13/pflag v1.0.10 // indirect
	github.com/subosito/gotenv v1.6.0 // indirect
	go.yaml.in/yaml/v3 v3.0.4 // indirect
	golang.org/x/net v0.33.0 // indirect
	golang.org/x/sys v0.29.0 // indirect
	golang.org/x/text v0.28.0 // indirect
)
