#!/usr/bin/env bash
# Запуск отдельного проверочного процесса, без сети и доступа к профилю.
set -eu
src=$(realpath "$1")
cases=$(realpath "$2")
runtime=$(realpath "$3")
native=$(realpath "$4")
tools=$(dirname "$(realpath "$0")")
mode=${5:-check}
case "$mode" in check|probe|catalog) ;; *) exit 2 ;; esac
timeout 1500s bwrap --unshare-all --die-with-parent --clearenv \
 --setenv HOME /tmp --setenv PATH /usr/bin \
 --setenv LUA_PATH '/lua/?.lua;/lua/?/init.lua;./?.lua;;' --setenv LUA_CPATH '/native/?.so;;' \
 --ro-bind /usr /usr --symlink usr/lib /lib --symlink usr/bin /bin --symlink usr/lib /lib64 \
 --proc /proc --dev /dev --tmpfs /tmp --ro-bind "$src" /src --ro-bind "$cases" /sample \
 --ro-bind "$tools" /checks --ro-bind "$runtime" /lua --ro-bind "$native" /native \
 --chdir /src /usr/bin/luajit "/checks/$mode.lua" </dev/null
