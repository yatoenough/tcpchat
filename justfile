cmd_path := "./cmd/yatonet"
bin_name := "yatonet"
build_dir := "build"

build:
    @go build -o {{ build_dir }}/{{ bin_name }} ./{{ cmd_path }}

run: build
    @./{{ build_dir }}/{{ bin_name }}

[unix]
clean:
    @rm -rf {{ build_dir }}
