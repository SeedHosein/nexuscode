#!/bin/sh
# Maintainer build only. Run from this directory on Linux x86-64.
set -eu
out=$PWD
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cd "$work"
mkdir src
for f in src/main.rs src/render.rs Cargo.toml Cargo.lock LICENSE; do
    curl -fsSL "https://raw.githubusercontent.com/SeedHosein/agent-terminal/4277d6332b4103accb88e3ba0fe92d04c6538827/$f" -o "$f"
done
cp "$out/adapter.rs" src/
cp /usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf src/font.ttf
python3 - <<'PY'
from pathlib import Path
for path in Path('src').glob('*.rs'):
    code = path.read_text().replace('std::fs::read("/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf")', 'Ok::<_,std::io::Error>(include_bytes!("font.ttf").to_vec())')
    if path.name == 'main.rs':
        code = code.replace('fn main(){', 'fn native_main(){') + '\ninclude!("adapter.rs");\n'
    path.write_text(code)
PY
export RUSTFLAGS='-C target-feature=+crt-static -C strip=symbols'
cargo build --release --target x86_64-unknown-linux-gnu --locked
gzip -n -9 -c "${CARGO_TARGET_DIR:-target}"/x86_64-unknown-linux-gnu/release/agent-terminal > "$out/linux-amd64.gz"
