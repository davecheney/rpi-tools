#!/usr/bin/env bash
# Build the SD card directory for the Raspberry Pi boards that TinyGo supports.
# Copy the contents of build/sdcard to the first FAT32 partition of a card.
#
# Usage: sdcard/build.sh
# UBOOT_REF and FIRMWARE_REF select other commits or tags.
set -euo pipefail

# Merged after v2027.01-rc3, tested on the Zero W, 1B, 2B, 3B and 4B.
UBOOT_REF=${UBOOT_REF:-55e5c6c34c519947641c3a02e449f09a6c5e8fad}
# Release 1.20260915.
FIRMWARE_REF=${FIRMWARE_REF:-6f0881cba8bea8ec24956a5718714730e9936ec5}
CROSS_COMPILE_32=${CROSS_COMPILE:-arm-none-eabi-}
CROSS_COMPILE_64=${CROSS_COMPILE_64:-aarch64-linux-gnu-}

UBOOT_URL=https://github.com/u-boot/u-boot
FIRMWARE_URL=https://github.com/raspberrypi/firmware

here=$(cd "$(dirname "$0")" && pwd)
build=$(dirname "$here")/build
src=$build/u-boot
out=$build/sdcard

# The name of each U-Boot image and its default configuration. Names that end in
# -64 are 64-bit images.
boards=(
	zero-w:rpi_0_w_defconfig
	1:rpi_defconfig
	2:rpi_2_defconfig
	3:rpi_3_32b_defconfig
	4:rpi_4_32b_defconfig
	4-64:rpi_4_defconfig
)

firmware=(
	bootcode.bin
	start.elf
	fixup.dat
	LICENCE.broadcom
	bcm2708-rpi-zero-w.dtb
	bcm2708-rpi-b-rev1.dtb # 1B revision 1
	bcm2708-rpi-b.dtb      # 1A, 1B revision 2
	bcm2708-rpi-b-plus.dtb # 1A+, 1B+
	bcm2709-rpi-2-b.dtb
	bcm2710-rpi-2-b.dtb    # 2B v1.2
	bcm2710-rpi-3-b.dtb
	start4.elf # the 4B has its boot code in an EEPROM
	fixup4.dat
	bcm2711-rpi-4-b.dtb
)

rm -rf "$out"
mkdir -p "$out"

for f in "${firmware[@]}"; do
	curl -fsSL --retry 3 -o "$out/$f" "$FIRMWARE_URL/raw/$FIRMWARE_REF/boot/$f"
done

[ -d "$src/.git" ] || git init -q "$src"
git -C "$src" fetch -q --depth 1 "$UBOOT_URL" "$UBOOT_REF"
git -C "$src" checkout -qf FETCH_HEAD
# U-Boot shows this logo at the top right of an HDMI display. To make it again:
# magick tinygo-logo.png -background black -alpha remove -alpha off -resize x160 \
#	-colors 256 -type Palette -compress none BMP3:sdcard/tinygo-logo.bmp
cp "$here/tinygo-logo.bmp" "$src/drivers/video/u_boot_logo.bmp"

for board in "${boards[@]}"; do
	name=${board%%:*}
	obj=$build/u-boot-$name
	config=$here/u-boot-${name%-64}.config
	cross=$CROSS_COMPILE_32
	[ "$name" = "${name%-64}" ] || cross=$CROSS_COMPILE_64
	export CROSS_COMPILE=$cross
	mkdir -p "$obj"
	{
		cat "$here/u-boot.config"
		[ ! -f "$config" ] || cat "$config"
		# A saved environment holds board data such as the MAC address.
		echo "CONFIG_ENV_FAT_FILE=\"uboot-$name.env\""
	} >"$obj/extra.config"
	make -s -C "$src" O="$obj" "${board#*:}"
	(cd "$src" && KCONFIG_CONFIG="$obj/.config" scripts/kconfig/merge_config.sh -m -O "$obj" "$obj/.config" "$obj/extra.config" >/dev/null)
	make -s -C "$src" O="$obj" olddefconfig
	while read -r line; do
		case $line in
		CONFIG_*) grep -qxF -- "$line" "$obj/.config" || { echo "$name: $line was not applied" >&2; exit 1; } ;;
		"# CONFIG_"*) ! grep -q "^${line:2:-11}=" "$obj/.config" || { echo "$name: $line was not applied" >&2; exit 1; } ;;
		esac
	done <"$obj/extra.config"
	make -s -C "$src" O="$obj" -j"${JOBS:-$(nproc)}" u-boot.bin
	cp "$obj/u-boot.bin" "$out/u-boot-$name.bin"
	echo "u-boot-$name.bin: $(strings "$obj/u-boot.bin" | grep -m1 -o 'U-Boot 20[^(]*')"
done

cp "$here/config.txt" "$out/"
cp "$src/Licenses/gpl-2.0.txt" "$out/LICENCE.u-boot"
cat >"$out/VERSIONS.txt" <<EOF
U-Boot (GPL-2.0, see LICENCE.u-boot)
  source $UBOOT_URL
  commit $(git -C "$src" rev-parse HEAD)
Raspberry Pi firmware (see LICENCE.broadcom)
  source $FIRMWARE_URL
  commit $FIRMWARE_REF
Boot logo
  source https://tinygo.org/images/tinygo-logo.png
  based on the Go gopher by Renée French, CC BY 4.0
  https://creativecommons.org/licenses/by/4.0/
Build script and U-Boot configuration
  source https://github.com/davecheney/rpi-tools
  commit $(git -C "$here" rev-parse HEAD 2>/dev/null || echo unknown)
EOF
ls -l "$out"
