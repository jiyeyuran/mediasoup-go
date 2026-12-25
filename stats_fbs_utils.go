package mediasoup

import (
	"strings"

	FbsRTC "github.com/jiyeyuran/mediasoup-go/v3/internal/FBS/RTC"
	FbsDTLSTypes "github.com/jiyeyuran/mediasoup-go/v3/internal/FBS/RTC/DTLS/Types"
	FbsRTP "github.com/jiyeyuran/mediasoup-go/v3/internal/FBS/RTC/RTP"
	FbsRTPTypes "github.com/jiyeyuran/mediasoup-go/v3/internal/FBS/RTC/RTP/Types"
)

func parseStats(response *FbsRTC.StatsCollectorGetStatsResponseT) []Stats {
	result := make([]Stats, 0, len(response.Stats))
	for _, record := range response.Stats {
		switch v := record.Data.Value.(type) {
		case *FbsDTLSTypes.DtlsCertificateStatsT:
			result = append(result, &CertificateStats{
				BaseStats:            BaseStats{Id: v.Id, Timestamp: v.Timestamp, Type: "certificate"},
				Fingerprint:          v.Fingerprint,
				FingerprintAlgorithm: "sha-" + strings.TrimPrefix(v.FingerprintAlgorithm.String(), "SHA"),
				Base64Certificate:    v.Base64Certificate,
			})
		case *FbsRTC.DataConsumerStatsT:
			result = append(result, &DataConsumerStats{
				BaseStats:      BaseStats{Id: v.Id, Timestamp: v.Timestamp, Type: "data-consumer"},
				Label:          v.Label,
				Protocol:       v.Protocol,
				SctpStreamId:   v.SctpStreamId,
				SctpState:      ifElse(v.SctpState != nil, func() SctpState { return SctpState(strings.ToLower(v.SctpState.String())) }),
				MessagesSent:   v.MessagesSent,
				BytesSent:      v.BytesSent,
				BufferedAmount: v.BufferedAmount,
			})
		case *FbsRTC.DataProducerStatsT:
			result = append(result, &DataProducerStats{
				BaseStats:        BaseStats{Id: v.Id, Timestamp: v.Timestamp, Type: "data-producer"},
				Label:            v.Label,
				Protocol:         v.Protocol,
				SctpStreamId:     v.SctpStreamId,
				SctpState:        ifElse(v.SctpState != nil, func() SctpState { return SctpState(strings.ToLower(v.SctpState.String())) }),
				MessagesReceived: v.MessagesReceived,
				BytesReceived:    v.BytesReceived,
			})
		case *FbsRTP.InboundRtpStatsT:
			result = append(result, &InboundRtpStats{
				BaseStats:                    BaseStats{Id: v.Id, Timestamp: v.Timestamp, Type: "inbound-rtp"},
				TransportId:                  v.TransportId,
				CodecId:                      v.CodecId,
				Ssrc:                         v.Ssrc,
				Kind:                         MediaKind(strings.ToLower(v.Kind.String())),
				RemoteId:                     v.RemoteId,
				Mid:                          v.Mid,
				Rid:                          v.Rid,
				RtxSsrc:                      v.RtxSsrc,
				PacketsReceived:              v.PacketsReceived,
				BytesReceived:                v.BytesReceived,
				HeaderBytesReceived:          v.HeaderBytesReceived,
				PacketsLost:                  v.PacketsLost,
				FractionLost:                 v.FractionLost,
				Jitter:                       v.Jitter,
				PacketsDiscarded:             v.PacketsDiscarded,
				PacketsFailedDecryption:      v.PacketsFailedDecryption,
				RetransmittedPacketsReceived: v.RetransmittedPacketsReceived,
				RetransmittedBytesReceived:   v.RetransmittedBytesReceived,
				PacketsRepaired:              v.PacketsRepaired,
				NackCount:                    v.NackCount,
				PliCount:                     v.PliCount,
				FirCount:                     v.FirCount,
				LastPacketReceivedTimestamp:  v.LastPacketReceivedTimestamp,
				VoiceActivityFlag:            v.VoiceActivityFlag,
				Score:                        v.Score,
				RecvBitrate:                  v.RecvBitrate,
				RecvBitrateByLayer:           parseBitrateByLayer(v.RecvBitrateByLayer),
			})
		case *FbsRTP.OutboundRtpStatsT:
			result = append(result, &OutboundRtpStats{
				BaseStats:                BaseStats{Id: v.Id, Timestamp: v.Timestamp, Type: "outbound-rtp"},
				TransportId:              v.TransportId,
				CodecId:                  v.CodecId,
				Ssrc:                     v.Ssrc,
				Kind:                     MediaKind(strings.ToLower(v.Kind.String())),
				RemoteId:                 v.RemoteId,
				Mid:                      v.Mid,
				Rid:                      v.Rid,
				RtxSsrc:                  v.RtxSsrc,
				Active:                   v.Active,
				ScalabilityMode:          v.ScalabilityMode,
				LastPacketSentTimestamp:  v.LastPacketSentTimestamp,
				VoiceActivityFlag:        v.VoiceActivityFlag,
				PacketsSent:              v.PacketsSent,
				BytesSent:                v.BytesSent,
				HeaderBytesSent:          v.HeaderBytesSent,
				RetransmittedPacketsSent: v.RetransmittedPacketsSent,
				RetransmittedBytesSent:   v.RetransmittedBytesSent,
				PacketsDiscardedOnSend:   v.PacketsDiscardedOnSend,
				BytesDiscardedOnSend:     v.BytesDiscardedOnSend,
				NackCount:                v.NackCount,
				PliCount:                 v.PliCount,
				FirCount:                 v.FirCount,
				Score:                    v.Score,
				SendBitrate:              v.SendBitrate,
			})
		case *FbsRTP.RemoteInboundRtpStatsT:
			result = append(result, &RemoteInboundRtpStats{
				BaseStats:                 BaseStats{Id: v.Id, Timestamp: v.Timestamp, Type: "remote-inbound-rtp"},
				TransportId:               v.TransportId,
				CodecId:                   v.CodecId,
				Ssrc:                      v.Ssrc,
				Kind:                      MediaKind(strings.ToLower(v.Kind.String())),
				LocalId:                   v.LocalId,
				PacketsReceived:           v.PacketsReceived,
				PacketsLost:               v.PacketsLost,
				FractionLost:              v.FractionLost,
				ReportsReceived:           v.ReportsReceived,
				Jitter:                    v.Jitter,
				RoundTripTime:             v.RoundTripTime,
				TotalRoundTripTime:        v.TotalRoundTripTime,
				RoundTripTimeMeasurements: v.RoundTripTimeMeasurements,
			})
		case *FbsRTP.RemoteOutboundRtpStatsT:
			result = append(result, &RemoteOutboundRtpStats{
				BaseStats:                 BaseStats{Id: v.Id, Timestamp: v.Timestamp, Type: "remote-outbound-rtp"},
				TransportId:               v.TransportId,
				CodecId:                   v.CodecId,
				Ssrc:                      v.Ssrc,
				Kind:                      MediaKind(strings.ToLower(v.Kind.String())),
				LocalId:                   v.LocalId,
				PacketsSent:               v.PacketsSent,
				BytesSent:                 v.BytesSent,
				RemoteTimestamp:           v.RemoteTimestamp,
				ReportsSent:               v.ReportsSent,
				RoundTripTime:             v.RoundTripTime,
				TotalRoundTripTime:        v.TotalRoundTripTime,
				RoundTripTimeMeasurements: v.RoundTripTimeMeasurements,
			})
		case *FbsRTPTypes.CodecStatsT:
			result = append(result, &CodecStats{
				BaseStats:   BaseStats{Id: v.Id, Timestamp: v.Timestamp, Type: "codec"},
				TransportId: v.TransportId,
				PayloadType: v.PayloadType,
				MimeType:    v.MimeType,
				ClockRate:   v.ClockRate,
				Channels:    v.Channels,
				SdpFmtpLine: v.SdpFmtpLine,
			})
		case *FbsRTC.SctpTransportStatsT:
			result = append(result, &SctpTransportStats{
				BaseStats:                BaseStats{Id: v.Id, Timestamp: v.Timestamp, Type: "sctp-transport"},
				TransportId:              v.TransportId,
				State:                    SctpState(strings.ToLower(v.State.String())),
				SmoothedRoundTripTime:    v.SmoothedRoundTripTime,
				CongestionWindow:         v.CongestionWindow,
				ReceiverWindow:           v.ReceiverWindow,
				Mtu:                      v.Mtu,
				UnackData:                v.UnackData,
				PacketsSent:              v.PacketsSent,
				PacketsReceived:          v.PacketsReceived,
				MessagesSent:             v.MessagesSent,
				MessagesReceived:         v.MessagesReceived,
				RetransmittedPacketsSent: v.RetransmittedPacketsSent,
				RetransmittedBytesSent:   v.RetransmittedBytesSent,
			})
		case *FbsRTC.TransportStatsT:
			result = append(result, &TransportStats{
				BaseStats:                     BaseStats{Id: v.Id, Timestamp: v.Timestamp, Type: "transport"},
				PacketsReceived:               v.PacketsReceived,
				PacketsSent:                   v.PacketsSent,
				BytesReceived:                 v.BytesReceived,
				BytesSent:                     v.BytesSent,
				RecvBitrate:                   v.RecvBitrate,
				SendBitrate:                   v.SendBitrate,
				RtpBytesReceived:              v.RtpBytesReceived,
				RtpBytesSent:                  v.RtpBytesSent,
				RecvRtpBitrate:                v.RecvRtpBitrate,
				SendRtpBitrate:                v.SendRtpBitrate,
				RetransmittedRtpBytesReceived: v.RetransmittedRtpBytesReceived,
				RetransmittedRtpBytesSent:     v.RetransmittedRtpBytesSent,
				RecvRetransmittedRtpBitrate:   v.RecvRetransmittedRtpBitrate,
				SendRetransmittedRtpBitrate:   v.SendRetransmittedRtpBitrate,
				ProbationRtpBytesSent:         v.ProbationRtpBytesSent,
				SendProbationRtpBitrate:       v.SendProbationRtpBitrate,
				AvailableOutgoingBitrate:      v.AvailableOutgoingBitrate,
				AvailableIncomingBitrate:      v.AvailableIncomingBitrate,
				RoundTripTime:                 v.RoundTripTime,
				IceRole:                       ifElse(v.IceRole != nil, func() string { return strings.ToLower(v.IceRole.String()) }),
				IceLocalUsernameFragment:      v.IceLocalUsernameFragment,
				IceState:                      ifElse(v.IceState != nil, func() IceState { return IceState(strings.ToLower(v.IceState.String())) }),
				SelectedTupleId:               v.SelectedTupleId,
				SelectedTupleChanges:          v.SelectedTupleChanges,
				DtlsState:                     ifElse(v.DtlsState != nil, func() DtlsState { return DtlsState(strings.ToLower(v.DtlsState.String())) }),
				DtlsRole:                      v.DtlsRole,
				TlsVersion:                    v.TlsVersion,
				DtlsCipher:                    v.DtlsCipher,
				TlsGroup:                      v.TlsGroup,
				LocalCertificateId:            v.LocalCertificateId,
				RemoteCertificateId:           v.RemoteCertificateId,
				SrtpCipher:                    v.SrtpCipher,
				SctpState:                     ifElse(v.SctpState != nil, func() SctpState { return SctpState(strings.ToLower(v.SctpState.String())) }),
			})
		case *FbsRTC.TransportTupleStatsT:
			result = append(result, &TupleStats{
				BaseStats:    BaseStats{Id: v.Id, Timestamp: v.Timestamp, Type: "tuple"},
				TransportId:  v.TransportId,
				LocalAddress: v.LocalAddress,
				LocalPort:    v.LocalPort,
				RemoteIp:     v.RemoteIp,
				RemotePort:   v.RemotePort,
				Protocol:     TransportProtocol(strings.ToLower(v.Protocol.String())),
				Rtcp:         v.Rtcp,
			})
		}
	}
	return result
}

func parseBitrateByLayer(layers []*FbsRTP.BitrateByLayerT) map[string]uint64 {
	if len(layers) == 0 {
		return nil
	}
	rates := make(map[string]uint64, len(layers))
	for _, layer := range layers {
		rates[layer.Layer] = layer.Bitrate
	}
	return rates
}
