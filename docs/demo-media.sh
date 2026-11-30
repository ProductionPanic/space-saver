#!/bin/sh
# Creates a folder of fictional photos and videos for docs/demo.tape:
#   sh docs/demo-media.sh demo-media
# Needs ffmpeg. Everything is generated (test patterns), nothing personal.
set -e
dir=${1:-demo-media}
mkdir -p "$dir/Holiday 2023" "$dir/Phone backup/Camera" "$dir/Old camcorder" "$dir/Screenshots"

ff() { ffmpeg -hide_banner -loglevel error -y "$@"; }

# Photos: large, high-quality JPEGs like a phone or camera makes.
i=1
for pat in testsrc2 mandelbrot smptehdbars rgbtestsrc testsrc2 mandelbrot; do
  ff -f lavfi -i "$pat=size=4032x3024,noise=alls=6:allf=t" -frames:v 1 -q:v 1 "$dir/Holiday 2023/IMG_$((4100 + i)).jpg"
  i=$((i + 1))
done
for n in 1 2 3 4; do
  ff -f lavfi -i "testsrc2=size=4000x3000,hue=h=$((n * 60)),noise=alls=5:allf=t" -frames:v 1 -q:v 1 "$dir/Phone backup/Camera/PXL_2024061$n.jpg"
done

# Videos: short, high-bitrate H.264 clips (phone style) and an old .avi.
ff -f lavfi -i "testsrc2=size=1920x1080:rate=30:duration=6,noise=alls=4:allf=t" -f lavfi -i "sine=frequency=330:duration=6" \
  -c:v libx264 -b:v 18M -c:a aac "$dir/Holiday 2023/beach.mp4"
ff -f lavfi -i "mandelbrot=size=1920x1080:rate=30,trim=duration=5" -f lavfi -i "sine=frequency=440:duration=5" \
  -c:v libx264 -b:v 16M -c:a aac "$dir/Phone backup/Camera/PXL_20240612_video.mp4"
ff -f lavfi -i "testsrc=size=1920x1080:rate=25:duration=8,noise=alls=12:allf=t" -f lavfi -i "sine=frequency=220:duration=8" \
  -c:v mpeg4 -q:v 1 -c:a pcm_s16le "$dir/Old camcorder/birthday_2009.avi"

# Formats space-saver lists but leaves alone.
ff -f lavfi -i "smptebars=size=1920x1080" -frames:v 1 "$dir/Screenshots/screenshot.png"
