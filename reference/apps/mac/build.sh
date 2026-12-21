#!/bin/sh
# Builds Channel.app in .local. Set SIGN_AS to a signing identity from
# `security find-identity -v -p codesigning`, or leave it out to sign for this
# Mac only.
set -eu
cd "$(dirname "$0")"
swift build -c release --product ChannelPlayer
app=.local/Channel.app
rm -rf "$app"
mkdir -p "$app/Contents/MacOS"
cp Info.plist "$app/Contents/"
cp "$(swift build -c release --show-bin-path)/ChannelPlayer" "$app/Contents/MacOS/"
codesign --force --options runtime --sign "${SIGN_AS:--}" "$app"
echo "Built $app"
