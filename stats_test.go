package mediasoup

import (
	"testing"

	flatbuffers "github.com/google/flatbuffers/go"
	FbsRTC "github.com/jiyeyuran/mediasoup-go/v3/internal/FBS/RTC"
	FbsRTP "github.com/jiyeyuran/mediasoup-go/v3/internal/FBS/RTC/RTP"
	FbsRTPTypes "github.com/jiyeyuran/mediasoup-go/v3/internal/FBS/RTC/RTP/Types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Exercise records that require an active RTP stream and RTCP reports.
func TestRtpStatsRoundTrip(t *testing.T) {
	response := &FbsRTC.StatsCollectorGetStatsResponseT{Stats: []*FbsRTC.StatsCollectorStatsT{
		{Data: &FbsRTC.StatsCollectorStatsDataT{
			Type: FbsRTC.StatsCollectorStatsDataInboundRtpStats,
			Value: &FbsRTP.InboundRtpStatsT{
				Id: "in", Timestamp: 123,
				Kind:               FbsRTPTypes.MediaKindVIDEO,
				RemoteId:           "remote-out",
				PacketsLost:        -1,
				VoiceActivityFlag:  ref(false),
				RecvBitrateByLayer: []*FbsRTP.BitrateByLayerT{{Layer: "0.0", Bitrate: 1 << 34}},
			},
		}},
		{Data: &FbsRTC.StatsCollectorStatsDataT{
			Type:  FbsRTC.StatsCollectorStatsDataRemoteOutboundRtpStats,
			Value: &FbsRTP.RemoteOutboundRtpStatsT{Id: "remote-out", Timestamp: 123, LocalId: "in", RoundTripTime: ref(0.125)},
		}},
		{Data: &FbsRTC.StatsCollectorStatsDataT{
			Type:  FbsRTC.StatsCollectorStatsDataRemoteInboundRtpStats,
			Value: &FbsRTP.RemoteInboundRtpStatsT{Id: "remote-in", Timestamp: 123, LocalId: "out", ReportsReceived: 5},
		}},
	}}
	builder := flatbuffers.NewBuilder(512)
	builder.Finish(response.Pack(builder))
	records := parseStats(FbsRTC.GetRootAsStatsCollectorGetStatsResponse(builder.FinishedBytes(), 0).UnPack())
	require.Len(t, records, 3)
	inbound := findStats[*InboundRtpStats](t, records)
	assert.EqualValues(t, "video", inbound.Kind)
	assert.EqualValues(t, -1, inbound.PacketsLost)
	assert.Equal(t, ref(false), inbound.VoiceActivityFlag)
	assert.Equal(t, uint64(1<<34), inbound.RecvBitrateByLayer["0.0"])
	remoteOut := findStats[*RemoteOutboundRtpStats](t, records)
	assert.Equal(t, inbound.RemoteId, remoteOut.Id)
	assert.Equal(t, inbound.Id, remoteOut.LocalId)
	assert.Equal(t, ref(0.125), remoteOut.RoundTripTime)
	remoteIn := findStats[*RemoteInboundRtpStats](t, records)
	assert.Nil(t, remoteIn.RoundTripTime)
	assert.EqualValues(t, 5, remoteIn.ReportsReceived)
}
