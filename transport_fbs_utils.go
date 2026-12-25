package mediasoup

import (
	"errors"
	"strings"

	FbsRTC "github.com/jiyeyuran/mediasoup-go/v2/internal/FBS/RTC"
	FbsDTLSTypes "github.com/jiyeyuran/mediasoup-go/v2/internal/FBS/RTC/DTLS/Types"
	FbsRTP "github.com/jiyeyuran/mediasoup-go/v2/internal/FBS/RTC/RTP"
	FbsRTPTypes "github.com/jiyeyuran/mediasoup-go/v2/internal/FBS/RTC/RTP/Types"
	FbsSCTPTypes "github.com/jiyeyuran/mediasoup-go/v2/internal/FBS/RTC/SCTP/Types"
	FbsSRTPTypes "github.com/jiyeyuran/mediasoup-go/v2/internal/FBS/RTC/SRTP/Types"
	FbsTransportTypes "github.com/jiyeyuran/mediasoup-go/v2/internal/FBS/RTC/TransportTypes"
)

func parseTransportTuple(tuple *FbsRTC.TransportTupleT) *TransportTuple {
	if tuple == nil {
		return nil
	}
	return &TransportTuple{
		LocalAddress: tuple.LocalAddress,
		LocalPort:    tuple.LocalPort,
		Protocol:     TransportProtocol(strings.ToLower(tuple.Protocol.String())),
		RemoteIp:     tuple.RemoteIp,
		RemotePort:   unref(tuple.RemotePort),
	}
}

func parseRtpPacketDump(packet *FbsRTP.PacketDumpT) *RtpPacketDump {
	if packet == nil {
		return nil
	}
	return ref(RtpPacketDump(*packet))
}

func parseSctpParameters(sctpParameters *FbsSCTPTypes.SctpParametersT) *SctpParameters {
	if sctpParameters == nil {
		return nil
	}
	return &SctpParameters{
		Port:                        sctpParameters.Port,
		MaxSendMessageSize:          sctpParameters.MaxSendMessageSize,
		MaxReceiveMessageSize:       sctpParameters.MaxReceiveMessageSize,
		SendBufferSize:              sctpParameters.SendBufferSize,
		PerStreamSendQueueLimit:     sctpParameters.PerStreamSendQueueLimit,
		MaxReceiverWindowBufferSize: sctpParameters.MaxReceiverWindowBufferSize,
		IsDataChannel:               sctpParameters.IsDataChannel,
	}
}

// parseSctpNegotiatedCapabilities returns nil until the SCTP association has been negotiated,
// since the worker reports zeroed capabilities while the association is not connected.
func parseSctpNegotiatedCapabilities(capabilities *FbsSCTPTypes.SctpNegotiatedCapabilitiesT) *SctpNegotiatedCapabilities {
	if capabilities == nil ||
		(capabilities.NegotiatedMaxOutboundStreams == 0 && capabilities.NegotiatedMaxInboundStreams == 0) {
		return nil
	}
	return &SctpNegotiatedCapabilities{
		NegotiatedMaxOutboundStreams: capabilities.NegotiatedMaxOutboundStreams,
		NegotiatedMaxInboundStreams:  capabilities.NegotiatedMaxInboundStreams,
	}
}

// convertTransportOptions builds the base transport options. Both bwe and options must already
// hold their defaults (BweOptions.withDefaults and SctpOptions.withDefaults).
func convertTransportOptions(
	bwe BweOptions,
	enableSctp bool,
	options SctpOptions,
	isDataChannel bool,
) (*FbsRTC.TransportOptionsT, error) {
	sctpZeroChecksum, err := serializeSctpZeroChecksum(options.SctpZeroChecksum)
	if err != nil {
		return nil, err
	}

	return &FbsRTC.TransportOptionsT{
		EnableBwe:                                   *bwe.EnableBwe,
		InitialAvailableOutgoingBitrate:             positiveUint64(bwe.InitialAvailableOutgoingBitrate),
		MaxIncomingBitrate:                          positiveUint64(bwe.MaxIncomingBitrate),
		MaxOutgoingBitrate:                          positiveUint64(bwe.MaxOutgoingBitrate),
		MinOutgoingBitrate:                          positiveUint64(bwe.MinOutgoingBitrate),
		EnableSctp:                                  enableSctp,
		MaxSendMessageSize:                          options.MaxSendMessageSize,
		MaxReceiveMessageSize:                       options.MaxReceiveMessageSize,
		SctpSendBufferSize:                          options.SctpSendBufferSize,
		SctpPerStreamSendQueueLimit:                 options.SctpPerStreamSendQueueLimit,
		SctpMaxReceiverWindowBufferSize:             options.SctpMaxReceiverWindowBufferSize,
		SctpDefaultStreamBufferedAmountLowThreshold: options.SctpDefaultStreamBufferedAmountLowThreshold,
		SctpZeroChecksum:                            sctpZeroChecksum,
		IsDataChannel:                               isDataChannel,
	}, nil
}

func serializeSctpZeroChecksum(value SctpZeroChecksum) (FbsSCTPTypes.SctpZeroChecksum, error) {
	switch value {
	case SctpZeroChecksumNone:
		return FbsSCTPTypes.SctpZeroChecksumNONE, nil
	case SctpZeroChecksumSctpOverDtls:
		return FbsSCTPTypes.SctpZeroChecksumSCTP_OVER_DTLS, nil
	case SctpZeroChecksumTrustedNetwork:
		return FbsSCTPTypes.SctpZeroChecksumTRUSTED_NETWORK, nil
	default:
		return 0, errors.New("invalid SctpZeroChecksum: " + string(value))
	}
}

func positiveUint64(value uint64) *uint64 {
	if value == 0 {
		return nil
	}
	return ref(value)
}

func parseSrtpParameters(srtpParameters *FbsSRTPTypes.SrtpParametersT) *SrtpParameters {
	if srtpParameters == nil {
		return nil
	}
	return &SrtpParameters{
		CryptoSuite: SrtpCryptoSuite(srtpParameters.CryptoSuite.String()),
		KeyBase64:   srtpParameters.KeyBase64,
	}
}

func convertSrtpParameters(srtpParameters *SrtpParameters) (*FbsSRTPTypes.SrtpParametersT, error) {
	if srtpParameters == nil {
		return nil, nil
	}
	key := strings.ToUpper(string(srtpParameters.CryptoSuite))
	cryptoSuite, ok := FbsSRTPTypes.EnumValuesSrtpCryptoSuite[key]
	if !ok {
		return nil, errors.New("invalid SrtpCryptoSuite: " + key)
	}
	keyBase64 := srtpParameters.KeyBase64
	if len(keyBase64) == 0 {
		return nil, errors.New("invalid SrtpParameters: missing KeyBase64")
	}
	return &FbsSRTPTypes.SrtpParametersT{
		CryptoSuite: cryptoSuite,
		KeyBase64:   srtpParameters.KeyBase64,
	}, nil
}

func convertRtpEncodingParameters(encoding *RtpEncodingParameters) *FbsRTPTypes.RtpEncodingParametersT {
	return &FbsRTPTypes.RtpEncodingParametersT{
		Ssrc:             orElse(encoding.Ssrc > 0, ref(encoding.Ssrc), nil),
		Rid:              encoding.Rid,
		CodecPayloadType: encoding.CodecPayloadType,
		Rtx: ifElse(encoding.Rtx != nil, func() *FbsRTPTypes.RtpRtxParametersT {
			return &FbsRTPTypes.RtpRtxParametersT{Ssrc: encoding.Rtx.Ssrc}
		}),
		Dtx:             encoding.Dtx,
		ScalabilityMode: encoding.ScalabilityMode,
		MaxBitrate:      orElse(encoding.MaxBitrate > 0, ref(encoding.MaxBitrate), nil),
	}
}

func convertTransportListenInfo(info TransportListenInfo) *FbsTransportTypes.ListenInfoT {
	return &FbsTransportTypes.ListenInfoT{
		Protocol:         orElse(info.Protocol == TransportProtocolTCP, FbsTransportTypes.ProtocolTCP, FbsTransportTypes.ProtocolUDP),
		Ip:               info.Ip,
		AnnouncedAddress: info.AnnouncedAddress,
		ExposeInternalIp: info.ExposeInternalIp,
		Port:             info.Port,
		PortRange: &FbsTransportTypes.PortRangeT{
			Min: info.PortRange.Min,
			Max: info.PortRange.Max,
		},
		Flags: &FbsTransportTypes.SocketFlagsT{
			Ipv6Only:     info.Flags.IPv6Only,
			UdpReusePort: info.Flags.UDPReusePort,
		},
		SendBufferSize:         info.SendBufferSize,
		RecvBufferSize:         info.RecvBufferSize,
		TcpValidationTimeoutMs: unref(info.TcpValidationTimeoutMs, 10000),
	}
}

func convertDtlsFingerprint(item DtlsFingerprint) *FbsDTLSTypes.DtlsFingerprintT {
	var algorithm FbsDTLSTypes.DtlsFingerprintAlgorithm

	switch item.Algorithm {
	case "sha-1":
		algorithm = FbsDTLSTypes.DtlsFingerprintAlgorithmSHA1

	case "sha-224":
		algorithm = FbsDTLSTypes.DtlsFingerprintAlgorithmSHA224

	case "sha-256":
		algorithm = FbsDTLSTypes.DtlsFingerprintAlgorithmSHA256

	case "sha-384":
		algorithm = FbsDTLSTypes.DtlsFingerprintAlgorithmSHA384

	case "sha-512":
		algorithm = FbsDTLSTypes.DtlsFingerprintAlgorithmSHA512

	default:
		key := strings.ToUpper(strings.Join(strings.Split(item.Algorithm, "-"), ""))
		algorithm = FbsDTLSTypes.EnumValuesDtlsFingerprintAlgorithm[key]
	}

	// avoid mediasoup crash
	if len(item.Value) == 0 {
		item.Value = "unknown"
	}

	return &FbsDTLSTypes.DtlsFingerprintT{
		Algorithm: algorithm,
		Value:     item.Value,
	}
}

func parseDtlsFingerprint(item *FbsDTLSTypes.DtlsFingerprintT) DtlsFingerprint {
	var algorithm string

	switch item.Algorithm {
	case FbsDTLSTypes.DtlsFingerprintAlgorithmSHA1:
		algorithm = "sha-1"

	case FbsDTLSTypes.DtlsFingerprintAlgorithmSHA224:
		algorithm = "sha-224"

	case FbsDTLSTypes.DtlsFingerprintAlgorithmSHA256:
		algorithm = "sha-256"

	case FbsDTLSTypes.DtlsFingerprintAlgorithmSHA384:
		algorithm = "sha-384"

	case FbsDTLSTypes.DtlsFingerprintAlgorithmSHA512:
		algorithm = "sha-512"

	default:
		algorithm = "sha-" + strings.TrimPrefix(item.Algorithm.String(), "SHA")
	}

	return DtlsFingerprint{
		Algorithm: algorithm,
		Value:     item.Value,
	}
}
