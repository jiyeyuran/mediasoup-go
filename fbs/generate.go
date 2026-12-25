package fbs

// Schemas follow mediasoup 3.40.0 worker/fbs. ChannelMessageRegistratorDump
// lives in FBS here to avoid an import cycle between FBS and FBS/Channel.
// This namespace change does not affect the wire format.
// Regenerate with flatc 25.12.19 from https://github.com/google/flatbuffers/releases.
//
//go:generate sh -c "flatc --go --gen-object-api --go-module-name github.com/jiyeyuran/mediasoup-go/v3/internal -o ../internal Worker.fbs channel/*.fbs RTC/*.fbs RTC/*/*.fbs"
