package mediasoup

import (
	"encoding/json"
	"math"

	FbsRTPTypes "github.com/jiyeyuran/mediasoup-go/v3/internal/FBS/RTC/RTP/Types"
)

func convertRtpParameters(rtpParameters *RtpParameters) *FbsRTPTypes.RtpParametersT {
	// Unknown header extension URIs cannot be represented in the worker, so drop them.
	headerExtensions := make([]*FbsRTPTypes.RtpHeaderExtensionParametersT, 0, len(rtpParameters.HeaderExtensions))
	for _, item := range rtpParameters.HeaderExtensions {
		uri, ok := convertHeaderExtensionUri(item.Uri)
		if !ok {
			continue
		}
		headerExtensions = append(headerExtensions, &FbsRTPTypes.RtpHeaderExtensionParametersT{
			Uri:        uri,
			Id:         item.Id,
			Encrypt:    item.Encrypt,
			Parameters: convertRtpCodecSpecificParameters(&item.Parameters),
		})
	}

	return &FbsRTPTypes.RtpParametersT{
		Mid: rtpParameters.Mid,
		Codecs: collect(rtpParameters.Codecs,
			func(item *RtpCodecParameters) *FbsRTPTypes.RtpCodecParametersT {
				return &FbsRTPTypes.RtpCodecParametersT{
					MimeType:    item.MimeType,
					PayloadType: item.PayloadType,
					ClockRate:   item.ClockRate,
					Channels:    orElse(item.Channels > 0, ref(item.Channels), nil),
					Parameters:  convertRtpCodecSpecificParameters(&item.Parameters),
					RtcpFeedback: collect(item.RtcpFeedback,
						func(item *RtcpFeedback) *FbsRTPTypes.RtcpFeedbackT {
							return &FbsRTPTypes.RtcpFeedbackT{
								Type:      item.Type,
								Parameter: item.Parameter,
							}
						}),
				}
			}),
		HeaderExtensions: headerExtensions,
		Encodings: collect(rtpParameters.Encodings,
			func(item *RtpEncodingParameters) *FbsRTPTypes.RtpEncodingParametersT {
				return &FbsRTPTypes.RtpEncodingParametersT{
					Ssrc:             orElse(item.Ssrc > 0, ref(item.Ssrc), nil),
					Rid:              item.Rid,
					CodecPayloadType: item.CodecPayloadType,
					Rtx: ifElse(item.Rtx != nil, func() *FbsRTPTypes.RtpRtxParametersT {
						return &FbsRTPTypes.RtpRtxParametersT{
							Ssrc: item.Rtx.Ssrc,
						}
					}),
					Dtx:             item.Dtx,
					ScalabilityMode: item.ScalabilityMode,
					MaxBitrate:      orElse(item.MaxBitrate > 0, ref(item.MaxBitrate), nil),
				}
			},
		),
		Rtcp: ifElse(rtpParameters.Rtcp != nil, func() *FbsRTPTypes.RtcpParametersT {
			return &FbsRTPTypes.RtcpParametersT{
				Cname:       rtpParameters.Rtcp.Cname,
				ReducedSize: unref(rtpParameters.Rtcp.ReducedSize, true),
			}
		}, func() *FbsRTPTypes.RtcpParametersT {
			return &FbsRTPTypes.RtcpParametersT{
				ReducedSize: true,
			}
		}),
		Msid: rtpParameters.Msid,
	}
}

func parseRtpParameters(rtpParameters *FbsRTPTypes.RtpParametersT) *RtpParameters {
	return &RtpParameters{
		Mid:              rtpParameters.Mid,
		Codecs:           collect(rtpParameters.Codecs, parseRtpCodecParameters),
		HeaderExtensions: collect(rtpParameters.HeaderExtensions, parseRtpHeaderExtensionParameters),
		Encodings:        collect(rtpParameters.Encodings, parseRtpEncodingParameters),
		Rtcp:             parseRtcpParameters(rtpParameters.Rtcp),
		Msid:             rtpParameters.Msid,
	}
}

func parseRtpCodecParameters(codec *FbsRTPTypes.RtpCodecParametersT) *RtpCodecParameters {
	h := H{}

	for _, param := range codec.Parameters {
		switch param.Value.Type {
		case FbsRTPTypes.KeyValueParametersValueKeyValueParametersInteger:
			h[param.Key] = param.Value.Value.(*FbsRTPTypes.KeyValueParametersIntegerT).Value

		case FbsRTPTypes.KeyValueParametersValueKeyValueParametersDouble:
			h[param.Key] = param.Value.Value.(*FbsRTPTypes.KeyValueParametersDoubleT).Value

		case FbsRTPTypes.KeyValueParametersValueKeyValueParametersString:
			h[param.Key] = param.Value.Value.(*FbsRTPTypes.KeyValueParametersStringT).Value
		}
	}

	parameters := RtpCodecSpecificParameters{}

	if len(h) > 0 {
		data, _ := json.Marshal(h)
		json.Unmarshal(data, &parameters)
	}

	return &RtpCodecParameters{
		MimeType:     codec.MimeType,
		PayloadType:  codec.PayloadType,
		ClockRate:    codec.ClockRate,
		Channels:     unref(codec.Channels),
		Parameters:   parameters,
		RtcpFeedback: collect(codec.RtcpFeedback, parseRtcpFeedback),
	}
}

func convertRtpCodecSpecificParameters(params *RtpCodecSpecificParameters) []*FbsRTPTypes.KeyValueParametersEntryT {
	h := H{}
	data, _ := json.Marshal(params)
	json.Unmarshal(data, &h)

	parameters := make([]*FbsRTPTypes.KeyValueParametersEntryT, 0, len(h))

	for k, v := range h {
		switch val := v.(type) {
		case string:
			parameters = append(parameters, &FbsRTPTypes.KeyValueParametersEntryT{
				Key: k,
				Value: &FbsRTPTypes.KeyValueParametersValueT{
					Type: FbsRTPTypes.KeyValueParametersValueKeyValueParametersString,
					Value: &FbsRTPTypes.KeyValueParametersStringT{
						Value: val,
					},
				},
			})

		case float64:
			// handle Integer.
			if math.Floor(val) == val {
				parameters = append(parameters, &FbsRTPTypes.KeyValueParametersEntryT{
					Key: k,
					Value: &FbsRTPTypes.KeyValueParametersValueT{
						Type: FbsRTPTypes.KeyValueParametersValueKeyValueParametersInteger,
						Value: &FbsRTPTypes.KeyValueParametersIntegerT{
							Value: int32(val),
						},
					},
				})
			} else {
				parameters = append(parameters, &FbsRTPTypes.KeyValueParametersEntryT{
					Key: k,
					Value: &FbsRTPTypes.KeyValueParametersValueT{
						Type: FbsRTPTypes.KeyValueParametersValueKeyValueParametersDouble,
						Value: &FbsRTPTypes.KeyValueParametersDoubleT{
							Value: val,
						},
					},
				})
			}

		}
	}

	return parameters
}

func parseRtpHeaderExtensionParameters(headerExtension *FbsRTPTypes.RtpHeaderExtensionParametersT) *RtpHeaderExtensionParameters {
	uri := ""
	switch headerExtension.Uri {
	case FbsRTPTypes.RtpHeaderExtensionUriTypeMID:
		uri = "urn:ietf:params:rtp-hdrext:sdes:mid"

	case FbsRTPTypes.RtpHeaderExtensionUriTypeRTP_STREAM_ID:
		uri = "urn:ietf:params:rtp-hdrext:sdes:rtp-stream-id"

	case FbsRTPTypes.RtpHeaderExtensionUriTypeREPAIRED_RTP_STREAM_ID:
		uri = "urn:ietf:params:rtp-hdrext:sdes:repaired-rtp-stream-id"

	case FbsRTPTypes.RtpHeaderExtensionUriTypeABS_SEND_TIME:
		uri = "http://www.webrtc.org/experiments/rtp-hdrext/abs-send-time"

	case FbsRTPTypes.RtpHeaderExtensionUriTypeTRANSPORT_WIDE_CC_01:
		uri = "http://www.ietf.org/id/draft-holmer-rmcat-transport-wide-cc-extensions-01"

	case FbsRTPTypes.RtpHeaderExtensionUriTypeSSRC_AUDIO_LEVEL:
		uri = "urn:ietf:params:rtp-hdrext:ssrc-audio-level"

	case FbsRTPTypes.RtpHeaderExtensionUriTypeDEPENDENCY_DESCRIPTOR:
		uri = "https://aomediacodec.github.io/av1-rtp-spec/#dependency-descriptor-rtp-header-extension"

	case FbsRTPTypes.RtpHeaderExtensionUriTypeVIDEO_ORIENTATION:
		uri = "urn:3gpp:video-orientation"

	case FbsRTPTypes.RtpHeaderExtensionUriTypeABS_CAPTURE_TIME:
		uri = "http://www.webrtc.org/experiments/rtp-hdrext/abs-capture-time"

	case FbsRTPTypes.RtpHeaderExtensionUriTypePLAYOUT_DELAY:
		uri = "urn:ietf:params:rtp-hdrext:playout-delay"

	case FbsRTPTypes.RtpHeaderExtensionUriTypeMEDIASOUP_PACKET_ID:
		uri = "urn:mediasoup:params:rtp-hdrext:packet-id"
	}

	return &RtpHeaderExtensionParameters{
		Uri:     uri,
		Id:      headerExtension.Id,
		Encrypt: headerExtension.Encrypt,
	}
}

func convertHeaderExtensionUri(uri string) (FbsRTPTypes.RtpHeaderExtensionUriType, bool) {
	switch uri {
	case "urn:ietf:params:rtp-hdrext:sdes:mid":
		return FbsRTPTypes.RtpHeaderExtensionUriTypeMID, true

	case "urn:ietf:params:rtp-hdrext:sdes:rtp-stream-id":
		return FbsRTPTypes.RtpHeaderExtensionUriTypeRTP_STREAM_ID, true

	case "urn:ietf:params:rtp-hdrext:sdes:repaired-rtp-stream-id":
		return FbsRTPTypes.RtpHeaderExtensionUriTypeREPAIRED_RTP_STREAM_ID, true

	case "http://www.webrtc.org/experiments/rtp-hdrext/abs-send-time":
		return FbsRTPTypes.RtpHeaderExtensionUriTypeABS_SEND_TIME, true

	case "http://www.ietf.org/id/draft-holmer-rmcat-transport-wide-cc-extensions-01":
		return FbsRTPTypes.RtpHeaderExtensionUriTypeTRANSPORT_WIDE_CC_01, true

	case "urn:ietf:params:rtp-hdrext:ssrc-audio-level":
		return FbsRTPTypes.RtpHeaderExtensionUriTypeSSRC_AUDIO_LEVEL, true

	case "https://aomediacodec.github.io/av1-rtp-spec/#dependency-descriptor-rtp-header-extension":
		return FbsRTPTypes.RtpHeaderExtensionUriTypeDEPENDENCY_DESCRIPTOR, true

	case "urn:3gpp:video-orientation":
		return FbsRTPTypes.RtpHeaderExtensionUriTypeVIDEO_ORIENTATION, true

	case "http://www.webrtc.org/experiments/rtp-hdrext/abs-capture-time":
		return FbsRTPTypes.RtpHeaderExtensionUriTypeABS_CAPTURE_TIME, true

	case "urn:ietf:params:rtp-hdrext:playout-delay":
		return FbsRTPTypes.RtpHeaderExtensionUriTypePLAYOUT_DELAY, true

	case "urn:mediasoup:params:rtp-hdrext:packet-id":
		return FbsRTPTypes.RtpHeaderExtensionUriTypeMEDIASOUP_PACKET_ID, true

	default:
		return 0, false
	}
}

func parseRtcpFeedback(rtcpFeedback *FbsRTPTypes.RtcpFeedbackT) *RtcpFeedback {
	return &RtcpFeedback{
		Type:      rtcpFeedback.Type,
		Parameter: rtcpFeedback.Parameter,
	}
}

func parseRtpEncodingParameters(encoding *FbsRTPTypes.RtpEncodingParametersT) *RtpEncodingParameters {
	return &RtpEncodingParameters{
		Ssrc:             unref(encoding.Ssrc),
		Rid:              encoding.Rid,
		CodecPayloadType: encoding.CodecPayloadType,
		Rtx: ifElse(encoding.Rtx != nil, func() *RtpEncodingRtx {
			return &RtpEncodingRtx{Ssrc: encoding.Rtx.Ssrc}
		}),
		Dtx:             encoding.Dtx,
		ScalabilityMode: encoding.ScalabilityMode,
		MaxBitrate:      unref(encoding.MaxBitrate),
	}
}

func parseRtcpParameters(rtcp *FbsRTPTypes.RtcpParametersT) *RtcpParameters {
	if rtcp == nil {
		return nil
	}
	return &RtcpParameters{
		Cname:       rtcp.Cname,
		ReducedSize: &rtcp.ReducedSize,
	}
}
