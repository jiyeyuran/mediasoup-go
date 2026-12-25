package mediasoup

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	FbsChannel "github.com/jiyeyuran/mediasoup-go/v3/internal/FBS/Channel"
	FbsRTC "github.com/jiyeyuran/mediasoup-go/v3/internal/FBS/RTC"
	FbsDTLSTypes "github.com/jiyeyuran/mediasoup-go/v3/internal/FBS/RTC/DTLS/Types"
	FbsDataConsumerTypes "github.com/jiyeyuran/mediasoup-go/v3/internal/FBS/RTC/DataConsumerTypes"
	FbsDataProducerTypes "github.com/jiyeyuran/mediasoup-go/v3/internal/FBS/RTC/DataProducerTypes"
	FbsICE "github.com/jiyeyuran/mediasoup-go/v3/internal/FBS/RTC/ICE"
	FbsRTPTypes "github.com/jiyeyuran/mediasoup-go/v3/internal/FBS/RTC/RTP/Types"
	FbsSCTPTypes "github.com/jiyeyuran/mediasoup-go/v3/internal/FBS/RTC/SCTP/Types"
	FbsTransportTypes "github.com/jiyeyuran/mediasoup-go/v3/internal/FBS/RTC/TransportTypes"
	"github.com/jiyeyuran/mediasoup-go/v3/internal/channel"
)

type internalTransportData struct {
	RouterId      string
	TransportId   string
	TransportType TransportType
	EnableBwe     bool
	AppData       H

	// Exactly one of the following is set, depending on TransportType.
	webRtcTransportData *WebRtcTransportData
	plainTransportData  *PlainTransportData
	pipeTransportData   *PipeTransportData

	// plain transport specific data
	RtcpMux bool
	Comedia bool

	// pipe transport specific data
	Rtx bool

	// additional functions
	GetProducerId            func(id string) *Producer
	GetDataProducerId        func(id string) *DataProducer
	GetRouterRtpCapabilities func() *RtpCapabilities
	OnAddProducer            func(producer *Producer)
	OnAddDataProducer        func(dataProducer *DataProducer)
	OnAddConsumer            func(consumer *Consumer)
	OnAddDataConsumer        func(dataConsumer *DataConsumer)
	OnRemoveProducer         func(producer *Producer)
	OnRemoveDataProducer     func(dataProducer *DataProducer)
	OnRemoveConsumer         func(consumer *Consumer)
	OnRemoveDataConsumer     func(dataConsumer *DataConsumer)
}

// transportData builds the public view holding the type specific data.
func (d *internalTransportData) transportData() *TransportData {
	return &TransportData{
		WebRtcTransportData: d.webRtcTransportData,
		PlainTransportData:  d.plainTransportData,
		PipeTransportData:   d.pipeTransportData,
	}
}

func (d *internalTransportData) sctpParameters() *SctpParameters {
	switch {
	case d.webRtcTransportData != nil:
		return d.webRtcTransportData.SctpParameters
	case d.plainTransportData != nil:
		return d.plainTransportData.SctpParameters
	case d.pipeTransportData != nil:
		return d.pipeTransportData.SctpParameters
	}
	return nil
}

func (d *internalTransportData) sctpNegotiatedCapabilities() *SctpNegotiatedCapabilities {
	switch {
	case d.webRtcTransportData != nil:
		return d.webRtcTransportData.SctpNegotiatedCapabilities
	case d.plainTransportData != nil:
		return d.plainTransportData.SctpNegotiatedCapabilities
	case d.pipeTransportData != nil:
		return d.pipeTransportData.SctpNegotiatedCapabilities
	}
	return nil
}

func (d *internalTransportData) setSctpNegotiatedCapabilities(capabilities *SctpNegotiatedCapabilities) {
	switch {
	case d.webRtcTransportData != nil:
		d.webRtcTransportData.SctpNegotiatedCapabilities = capabilities
	case d.plainTransportData != nil:
		d.plainTransportData.SctpNegotiatedCapabilities = capabilities
	case d.pipeTransportData != nil:
		d.pipeTransportData.SctpNegotiatedCapabilities = capabilities
	}
}

func (d *internalTransportData) setSctpState(state SctpState) {
	switch {
	case d.webRtcTransportData != nil:
		d.webRtcTransportData.SctpState = state
	case d.plainTransportData != nil:
		d.plainTransportData.SctpState = state
	case d.pipeTransportData != nil:
		d.pipeTransportData.SctpState = state
	}
}

type Transport struct {
	baseListener

	channel *channel.Channel
	sub     *channel.Subscription
	data    *internalTransportData
	logger  *slog.Logger
	closed  bool

	// cname for producers
	cname     string
	cnameOnce sync.Once

	producers     sync.Map
	consumers     sync.Map
	dataProducers sync.Map
	dataConsumers sync.Map

	streamIds sync.Map
	nextMid   uint32

	sctpStreamMu     sync.Mutex
	nextSctpStreamId uint16

	// event handlers
	newConsumerListeners                listenerList[func(context.Context, *Consumer)]
	newProducerListeners                listenerList[func(context.Context, *Producer)]
	newDataConsumerListeners            listenerList[func(context.Context, *DataConsumer)]
	newDataProducerListeners            listenerList[func(context.Context, *DataProducer)]
	tupleListeners                      listenerList[func(TransportTuple)]
	rtcpTupleListeners                  listenerList[func(TransportTuple)]
	sctpStateChangeListeners            listenerList[func(SctpState)]
	sctpNegotiatedCapabilitiesListeners listenerList[func(SctpNegotiatedCapabilities)]
	iceStateChangeListeners             listenerList[func(IceState)]
	iceSelectedTupleChangeListeners     listenerList[func(TransportTuple)]
	dtlsStateChangeListeners            listenerList[func(DtlsState)]
	rtcpListeners                       listenerList[func([]byte)]
	traceListeners                      listenerList[func(*TransportTraceEventData)]
	routerCloseListeners                listenerList[func(context.Context)]
}

func newTransport(channel *channel.Channel, logger *slog.Logger, data *internalTransportData) *Transport {
	t := &Transport{
		channel: channel,
		data:    data,
		logger:  logger.With("transportId", data.TransportId, "transportType", data.TransportType),
	}
	t.handleWorkerNotifications()
	return t
}

func (t *Transport) Id() string {
	return t.data.TransportId
}

func (t *Transport) Type() TransportType {
	return t.data.TransportType
}

func (t *Transport) Data() TransportData {
	t.mu.RLock()
	defer t.mu.RUnlock()

	return *t.data.transportData().clone()
}

func (t *Transport) AppData() H {
	return t.data.AppData
}

func (t *Transport) Closed() bool {
	t.mu.RLock()
	defer t.mu.RUnlock()

	return t.closed
}

func (t *Transport) Close() error {
	return t.CloseContext(context.Background())
}

func (t *Transport) CloseContext(ctx context.Context) error {
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return nil
	}
	t.logger.DebugContext(ctx, "Close()")

	_, err := t.channel.Request(ctx, &FbsChannel.ChannelRequestT{
		HandlerId: t.data.RouterId,
		Body: &FbsChannel.ChannelRequestBodyT{
			Type: FbsChannel.ChannelRequestBodyRouterCloseTransport,
			Value: &FbsRTC.RouterCloseTransportRequestT{
				TransportId: t.Id(),
			},
		},
	})
	if err != nil {
		t.mu.Unlock()
		return err
	}
	t.closed = true
	t.mu.Unlock()

	t.cleanupAfterClosed(ctx)
	return nil
}

// Dump transport.
func (t *Transport) Dump() (*TransportDump, error) {
	return t.DumpContext(context.Background())
}

func (t *Transport) DumpContext(ctx context.Context) (*TransportDump, error) {
	t.logger.DebugContext(ctx, "Dump()")

	msg, err := t.channel.Request(ctx, &FbsChannel.ChannelRequestT{
		Body: &FbsChannel.ChannelRequestBodyT{
			Type:  FbsChannel.ChannelRequestBodyTransportDump,
			Value: &FbsRTC.TransportDumpRequestT{},
		},
		HandlerId: t.Id(),
	})
	if err != nil {
		return nil, err
	}

	parseBaseTransportDump := func(dump *FbsRTC.TransportBaseDumpT) BaseTransportDump {
		return BaseTransportDump{
			Id:          dump.Id,
			Type:        t.Type(),
			Direct:      dump.Direct,
			ProducerIds: dump.ProducerIds,
			ConsumerIds: dump.ConsumerIds,
			MapSsrcConsumerId: collect(dump.MapSsrcConsumerId,
				func(item *FbsRTC.TransportSsrcConsumerEntryT) KeyValue[uint32, string] {
					return KeyValue[uint32, string]{
						Key:   item.Ssrc,
						Value: item.ConsumerId,
					}
				}),
			MapRtxSsrcConsumerId: collect(dump.MapRtxSsrcConsumerId,
				func(item *FbsRTC.TransportSsrcConsumerEntryT) KeyValue[uint32, string] {
					return KeyValue[uint32, string]{
						Key:   item.Ssrc,
						Value: item.ConsumerId,
					}
				}),
			DataProducerIds:         dump.DataProducerIds,
			DataConsumerIds:         dump.DataConsumerIds,
			RecvRtpExtensionMapping: (*RtpExtensionMapping)(dump.RecvRtpExtensionMapping),
			RtpListener: &RtpListenerDump{
				SsrcTable: collect(dump.RtpListener.SsrcTable,
					func(item *FbsRTC.RtpListenerSsrcEntryT) KeyValue[uint32, string] {
						return KeyValue[uint32, string]{
							Key:   item.Ssrc,
							Value: item.ProducerId,
						}
					}),
				MidTable: collect(dump.RtpListener.MidTable,
					func(item *FbsRTC.RtpListenerMidEntryT) KeyValue[string, string] {
						return KeyValue[string, string]{
							Key:   item.Mid,
							Value: item.ProducerId,
						}
					}),
				RidTable: collect(dump.RtpListener.RidTable,
					func(item *FbsRTC.RtpListenerRidEntryT) KeyValue[string, string] {
						return KeyValue[string, string]{
							Key:   item.Rid,
							Value: item.ProducerId,
						}
					}),
			},
			MaxSendMessageSize:    dump.MaxSendMessageSize,
			MaxReceiveMessageSize: dump.MaxReceiveMessageSize,
			SctpParameters:        parseSctpParameters(dump.SctpParameters),
			SctpState: ifElse(dump.SctpState != nil, func() SctpState {
				return SctpState(strings.ToLower(dump.SctpState.String()))
			}),
			SctpNegotiatedCapabilities: parseSctpNegotiatedCapabilities(dump.SctpNegotiatedCapabilities),
			SctpListener: ifElse(dump.SctpListener != nil, func() *SctpListener {
				return &SctpListener{
					StreamIdTable: collect(dump.SctpListener.StreamIdTable,
						func(item *FbsRTC.SctpListenerStreamIdEntryT) KeyValue[uint16, string] {
							return KeyValue[uint16, string]{
								Key:   item.StreamId,
								Value: item.DataProducerId,
							}
						}),
				}
			}),
			TraceEventTypes: collect(dump.TraceEventTypes,
				func(item FbsTransportTypes.TraceEventType) TransportTraceEventType {
					return TransportTraceEventType(strings.ToLower(item.String()))
				}),
		}
	}

	switch t.Type() {
	case TransportWebRTC:
		resp := msg.(*FbsRTC.WebRtcTransportDumpT)
		dump := &TransportDump{
			BaseTransportDump: parseBaseTransportDump(resp.Base),
			WebRtcTransportDump: &WebRtcTransportDump{
				IceRole: strings.ToLower(resp.IceRole.String()),
				IceParameters: IceParameters{
					UsernameFragment: resp.IceParameters.UsernameFragment,
					Password:         resp.IceParameters.Password,
				},
				IceCandidates: collect(resp.IceCandidates,
					func(item *FbsICE.IceCandidateT) IceCandidate {
						return IceCandidate{
							Foundation: item.Foundation,
							Priority:   item.Priority,
							Address:    item.Address,
							Protocol:   TransportProtocol(strings.ToLower(item.Protocol.String())),
							Port:       item.Port,
							Type:       strings.ToLower(item.Type.String()),
							TcpType: ifElse(item.TcpType != nil, func() string {
								return strings.ToLower(item.TcpType.String())
							}),
						}
					}),
				IceState:         IceState(strings.ToLower(resp.IceState.String())),
				IceSelectedTuple: parseTransportTuple(resp.IceSelectedTuple),
				DtlsParameters: DtlsParameters{
					Role: DtlsRole(strings.ToLower(resp.DtlsParameters.Role.String())),
					Fingerprints: collect(resp.DtlsParameters.Fingerprints,
						func(item *FbsDTLSTypes.DtlsFingerprintT) DtlsFingerprint {
							return DtlsFingerprint{
								Algorithm: strings.ToLower(item.Algorithm.String()),
								Value:     item.Value,
							}
						},
					),
				},
				DtlsState: DtlsState(strings.ToLower(resp.DtlsState.String())),
			},
		}

		return dump, nil

	case TransportPlain:
		resp := msg.(*FbsRTC.PlainTransportDumpT)
		dump := &TransportDump{
			BaseTransportDump: parseBaseTransportDump(resp.Base),
			PlainTransportDump: &PlainTransportDump{
				RtcpMux:        resp.RtcpMux,
				Comedia:        resp.Comedia,
				Tuple:          *parseTransportTuple(resp.Tuple),
				RtcpTuple:      parseTransportTuple(resp.Tuple),
				SrtpParameters: parseSrtpParameters(resp.SrtpParameters),
			},
		}

		return dump, nil

	case TransportPipe:
		resp := msg.(*FbsRTC.PipeTransportDumpT)
		dump := &TransportDump{
			BaseTransportDump: parseBaseTransportDump(resp.Base),
			PipeTransportDump: &PipeTransportDump{
				Tuple:          *parseTransportTuple(resp.Tuple),
				Rtx:            resp.Rtx,
				SrtpParameters: parseSrtpParameters(resp.SrtpParameters),
			},
		}

		return dump, nil

	case TransportDirect:
		resp := msg.(*FbsRTC.DirectTransportDumpT)
		dump := &TransportDump{
			BaseTransportDump: parseBaseTransportDump(resp.Base),
		}

		return dump, nil

	default:
		return nil, fmt.Errorf("unknown transport type: %s", t.Type())
	}
}

// GetStats returns the Transport stats.
func (t *Transport) GetStats() ([]Stats, error) {
	return t.GetStatsContext(context.Background())
}

func (t *Transport) GetStatsContext(ctx context.Context) ([]Stats, error) {
	t.logger.DebugContext(ctx, "GetStats()")

	msg, err := t.channel.Request(ctx, &FbsChannel.ChannelRequestT{
		Body: &FbsChannel.ChannelRequestBodyT{
			Type:  FbsChannel.ChannelRequestBodyTransportGetStats,
			Value: &FbsRTC.TransportGetStatsRequestT{},
		},
		HandlerId: t.Id(),
	})
	if err != nil {
		return nil, err
	}
	return parseStats(msg.(*FbsRTC.StatsCollectorGetStatsResponseT)), nil
}

// Connect provide the Transport remote parameters.
func (t *Transport) Connect(connectOpts *TransportConnectOptions) error {
	return t.ConnectContext(context.Background(), connectOpts)
}

func (t *Transport) ConnectContext(ctx context.Context, connectOpts *TransportConnectOptions) error {
	t.logger.DebugContext(ctx, "Connect()")

	srtpParameters, err := convertSrtpParameters(connectOpts.SrtpParameters)
	if err != nil {
		return err
	}
	switch t.Type() {
	case TransportWebRTC:
		role := FbsDTLSTypes.EnumValuesDtlsRole[strings.ToUpper(string(connectOpts.DtlsParameters.Role))]
		fingerprints := collect(connectOpts.DtlsParameters.Fingerprints, convertDtlsFingerprint)

		resp, err := t.channel.Request(ctx, &FbsChannel.ChannelRequestT{
			HandlerId: t.Id(),
			Body: &FbsChannel.ChannelRequestBodyT{
				Type: FbsChannel.ChannelRequestBodyWebRtcTransportConnect,
				Value: &FbsRTC.WebRtcTransportConnectRequestT{
					DtlsParameters: &FbsDTLSTypes.DtlsParametersT{
						Role:         role,
						Fingerprints: fingerprints,
					},
				},
			},
		})
		if err != nil {
			return err
		}
		result := resp.(*FbsRTC.WebRtcTransportConnectResponseT)
		// Update data.
		t.mu.Lock()
		t.data.webRtcTransportData.DtlsParameters.Role = DtlsRole(strings.ToLower(result.DtlsLocalRole.String()))
		t.mu.Unlock()

	case TransportPlain:
		resp, err := t.channel.Request(ctx, &FbsChannel.ChannelRequestT{
			HandlerId: t.Id(),
			Body: &FbsChannel.ChannelRequestBodyT{
				Type: FbsChannel.ChannelRequestBodyPlainTransportConnect,
				Value: &FbsRTC.PlainTransportConnectRequestT{
					Ip:             connectOpts.Ip,
					Port:           connectOpts.Port,
					RtcpPort:       connectOpts.RtcpPort,
					SrtpParameters: srtpParameters,
				},
			},
		})
		if err != nil {
			return err
		}
		result := resp.(*FbsRTC.PlainTransportConnectResponseT)
		// Update data.
		t.mu.Lock()
		data := t.data.plainTransportData
		if tuple := parseTransportTuple(result.Tuple); tuple != nil {
			data.Tuple = *tuple
		}
		data.RtcpTuple = parseTransportTuple(result.RtcpTuple)
		data.SrtpParameters = parseSrtpParameters(result.SrtpParameters)
		t.mu.Unlock()

	case TransportPipe:
		resp, err := t.channel.Request(ctx, &FbsChannel.ChannelRequestT{
			HandlerId: t.Id(),
			Body: &FbsChannel.ChannelRequestBodyT{
				Type: FbsChannel.ChannelRequestBodyPipeTransportConnect,
				Value: &FbsRTC.PipeTransportConnectRequestT{
					Ip:             connectOpts.Ip,
					Port:           connectOpts.Port,
					SrtpParameters: srtpParameters,
				},
			},
		})
		if err != nil {
			return err
		}
		result := resp.(*FbsRTC.PipeTransportConnectResponseT)
		// Update data.
		t.mu.Lock()
		t.data.pipeTransportData.Tuple = *parseTransportTuple(result.Tuple)
		t.mu.Unlock()
	}

	return nil
}

// RestartIce restarts webrtc transport ICE.
func (t *Transport) RestartIce() (*IceParameters, error) {
	return t.RestartIceContext(context.Background())
}

func (t *Transport) RestartIceContext(ctx context.Context) (*IceParameters, error) {
	if t.Type() != TransportWebRTC {
		return nil, ErrNotImplemented
	}
	t.logger.DebugContext(ctx, "RestartIce()")

	msg, err := t.channel.Request(ctx, &FbsChannel.ChannelRequestT{
		Body: &FbsChannel.ChannelRequestBodyT{
			Type:  FbsChannel.ChannelRequestBodyWebRtcTransportRestartIce,
			Value: &FbsRTC.WebRtcTransportRestartIceRequestT{},
		},
		HandlerId: t.Id(),
	})
	if err != nil {
		return nil, err
	}
	result := msg.(*FbsRTC.WebRtcTransportRestartIceResponseT)
	iceParameters := IceParameters{
		UsernameFragment: result.IceParameters.UsernameFragment,
		Password:         result.IceParameters.Password,
		IceLite:          result.IceParameters.IceLite,
	}

	// Update data.
	t.mu.Lock()
	t.data.webRtcTransportData.IceParameters = iceParameters
	t.mu.Unlock()

	return &iceParameters, nil
}

// SetMaxIncomingBitrate set maximum incoming bitrate for receiving media.
func (t *Transport) SetMaxIncomingBitrate(bitrate uint64) error {
	return t.SetMaxIncomingBitrateContext(context.Background(), bitrate)
}

func (t *Transport) SetMaxIncomingBitrateContext(ctx context.Context, bitrate uint64) error {
	if t.Type() == TransportDirect {
		return ErrNotImplemented
	}
	t.logger.DebugContext(ctx, "SetMaxIncomingBitrate()")

	_, err := t.channel.Request(ctx, &FbsChannel.ChannelRequestT{
		HandlerId: t.Id(),
		Body: &FbsChannel.ChannelRequestBodyT{
			Type: FbsChannel.ChannelRequestBodyTransportSetMaxIncomingBitrate,
			Value: &FbsRTC.TransportSetMaxIncomingBitrateRequestT{
				MaxIncomingBitrate: bitrate,
			},
		},
	})
	return err
}

// SetMaxOutgoingBitrate set maximum outgoing bitrate for sending media.
func (t *Transport) SetMaxOutgoingBitrate(bitrate uint64) error {
	return t.SetMaxOutgoingBitrateContext(context.Background(), bitrate)
}

func (t *Transport) SetMaxOutgoingBitrateContext(ctx context.Context, bitrate uint64) error {
	if t.Type() == TransportDirect {
		return ErrNotImplemented
	}
	t.logger.DebugContext(ctx, "SetMaxOutgoingBitrate()")

	_, err := t.channel.Request(ctx, &FbsChannel.ChannelRequestT{
		HandlerId: t.Id(),
		Body: &FbsChannel.ChannelRequestBodyT{
			Type: FbsChannel.ChannelRequestBodyTransportSetMaxOutgoingBitrate,
			Value: &FbsRTC.TransportSetMaxOutgoingBitrateRequestT{
				MaxOutgoingBitrate: bitrate,
			},
		},
	})
	return err
}

// SetMinOutgoingBitrate set minimum outgoing bitrate for sending media.
func (t *Transport) SetMinOutgoingBitrate(bitrate uint64) error {
	return t.SetMinOutgoingBitrateContext(context.Background(), bitrate)
}

func (t *Transport) SetMinOutgoingBitrateContext(ctx context.Context, bitrate uint64) error {
	if t.Type() == TransportDirect {
		return ErrNotImplemented
	}
	t.logger.DebugContext(ctx, "SetMinOutgoingBitrate()")

	_, err := t.channel.Request(ctx, &FbsChannel.ChannelRequestT{
		HandlerId: t.Id(),
		Body: &FbsChannel.ChannelRequestBodyT{
			Type: FbsChannel.ChannelRequestBodyTransportSetMinOutgoingBitrate,
			Value: &FbsRTC.TransportSetMinOutgoingBitrateRequestT{
				MinOutgoingBitrate: bitrate,
			},
		},
	})
	return err
}

// SendRtcp send RTCP packet.
func (t *Transport) SendRtcp(data []byte) error {
	return t.SendRtcpContext(context.Background(), data)
}

func (t *Transport) SendRtcpContext(ctx context.Context, data []byte) error {
	if t.Type() != TransportDirect {
		return ErrNotImplemented
	}
	t.logger.DebugContext(ctx, "SendRtcp()")

	return t.channel.Notify(ctx, &FbsChannel.ChannelNotificationT{
		HandlerId: t.Id(),
		Body: &FbsChannel.ChannelNotificationBodyT{
			Type: FbsChannel.ChannelNotificationBodyTransportSendRtcp,
			Value: &FbsRTC.TransportSendRtcpNotificationT{
				Data: data,
			},
		},
	})
}

// EnableTraceEvent enables 'trace' events: "probation", "bwe".
func (t *Transport) EnableTraceEvent(events []TransportTraceEventType) error {
	return t.EnableTraceEventContext(context.Background(), events)
}

func (t *Transport) EnableTraceEventContext(ctx context.Context, events []TransportTraceEventType) error {
	t.logger.DebugContext(ctx, "EnableTraceEvent()")

	events = filter(events, func(typ TransportTraceEventType) bool {
		_, ok := FbsTransportTypes.EnumValuesTraceEventType[strings.ToUpper(string(typ))]
		return ok
	})

	_, err := t.channel.Request(ctx, &FbsChannel.ChannelRequestT{
		HandlerId: t.Id(),
		Body: &FbsChannel.ChannelRequestBodyT{
			Type: FbsChannel.ChannelRequestBodyTransportEnableTraceEvent,
			Value: &FbsRTC.TransportEnableTraceEventRequestT{
				Events: collect(events, func(item TransportTraceEventType) FbsTransportTypes.TraceEventType {
					return FbsTransportTypes.EnumValuesTraceEventType[strings.ToUpper(string(item))]
				}),
			},
		},
	})
	return err
}

// Produce creates a Producer.
func (t *Transport) Produce(options *ProducerOptions) (*Producer, error) {
	return t.ProduceContext(context.Background(), options)
}

func (t *Transport) ProduceContext(ctx context.Context, options *ProducerOptions) (*Producer, error) {
	t.logger.DebugContext(ctx, "Produce()")

	id := options.Id
	kind := options.Kind
	rtpParameters := clone(options.RtpParameters)

	if len(id) > 0 {
		if t.data.GetProducerId(id) != nil {
			return nil, fmt.Errorf(`a Producer with same id "%s" already exists`, id)
		}
	} else {
		id = UUID(ProducerIDPrefix)
	}
	if rtpParameters == nil {
		rtpParameters = &RtpParameters{}
	}
	if rtpParameters.Rtcp == nil {
		rtpParameters.Rtcp = &RtcpParameters{}
	}

	err := validateRtpParameters(rtpParameters)
	if err != nil {
		return nil, fmt.Errorf("validate rtp parameters failed: %w", err)
	}

	// A transport that does not run bandwidth estimation must not negotiate it.
	if !t.data.EnableBwe {
		disableBweInRtpParameters(rtpParameters)
	}

	// If missing or empty encodings, add one.
	if len(rtpParameters.Encodings) == 0 {
		rtpParameters.Encodings = []*RtpEncodingParameters{{}}
	}

	// Don't do this in PipeTransports since there we must keep CNAME value in each Producer.
	if t.Type() != TransportPipe {
		t.cnameOnce.Do(func() {
			// If CNAME is given and we don't have yet a CNAME for Producers in this Transport, take it.
			if cname := rtpParameters.Rtcp.Cname; len(cname) > 0 {
				t.cname = cname
			} else {
				// Otherwise if we don't have yet a CNAME for Producers and the RTP parameters
				// do not include CNAME, create a random one.
				t.cname = randString(8)
			}
		})
		// Override Producer's CNAME.
		rtpParameters.Rtcp.Cname = t.cname
	} else if len(rtpParameters.Rtcp.Cname) == 0 {
		// PipeTransports keep the CNAME of each Producer, but a Producer without a
		// CNAME still gets a random one, as in the Node implementation.
		rtpParameters.Rtcp.Cname = randString(8)
	}

	routerRtpCapabilities := t.data.GetRouterRtpCapabilities()
	rtpMapping, err := getProducerRtpParametersMapping(rtpParameters, routerRtpCapabilities)
	if err != nil {
		return nil, err
	}

	consumableRtpParameters := getConsumableRtpParameters(
		kind,
		rtpParameters,
		routerRtpCapabilities,
		rtpMapping,
	)

	msg, err := t.channel.Request(ctx, &FbsChannel.ChannelRequestT{
		HandlerId: t.Id(),
		Body: &FbsChannel.ChannelRequestBodyT{
			Type: FbsChannel.ChannelRequestBodyTransportProduce,
			Value: &FbsRTC.TransportProduceRequestT{
				ProducerId:    id,
				Kind:          FbsRTPTypes.EnumValuesMediaKind[strings.ToUpper(string(kind))],
				RtpParameters: convertRtpParameters(rtpParameters),
				RtpMapping: &FbsRTC.ProducerRtpMappingT{
					Codecs: collect(rtpMapping.Codecs,
						func(item *RtpMappingCodec) *FbsRTC.ProducerRtpCodecMappingT {
							return &FbsRTC.ProducerRtpCodecMappingT{
								PayloadType:       item.PayloadType,
								MappedPayloadType: item.MappedPayloadType,
							}
						}),
					Encodings: collect(rtpMapping.Encodings,
						func(item *RtpMappingEncoding) *FbsRTC.ProducerRtpEncodingMappingT {
							return &FbsRTC.ProducerRtpEncodingMappingT{
								Rid:        item.Rid,
								Ssrc:       item.Ssrc,
								MappedSsrc: item.MappedSsrc,
							}
						}),
				},
				Paused:                                 options.Paused,
				KeyFrameRequestDelay:                   options.KeyFrameRequestDelay,
				EnableMediasoupPacketIdHeaderExtension: options.EnableMediasoupPacketIdHeaderExtension,
			},
		},
	})
	if err != nil {
		return nil, err
	}

	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return nil, ErrTransportClosed
	}
	result := msg.(*FbsRTC.TransportProduceResponseT)

	producer := newProducer(t.channel, t.logger, &producerData{
		TransportId:             t.Id(),
		ProducerId:              id,
		Kind:                    kind,
		RtpParameters:           rtpParameters,
		Type:                    ProducerType(strings.ToLower(result.Type.String())),
		ConsumableRtpParameters: consumableRtpParameters,
		Paused:                  options.Paused,
		AppData:                 orElse(options.AppData != nil, options.AppData, H{}),
	})

	t.producers.Store(id, producer)
	safeCall(t.data.OnAddProducer, producer)

	producer.OnClose(func(ctx context.Context) {
		t.producers.Delete(id)
		safeCall(t.data.OnRemoveProducer, producer)
	})

	listeners := t.newProducerListeners.list()

	t.mu.Unlock()

	for _, listener := range listeners {
		listener(ctx, producer)
	}

	return producer, nil
}

// Consume creates a Consumer.
func (t *Transport) Consume(options *ConsumerOptions) (*Consumer, error) {
	return t.ConsumeContext(context.Background(), options)
}

func (t *Transport) ConsumeContext(ctx context.Context, options *ConsumerOptions) (*Consumer, error) {
	t.logger.DebugContext(ctx, "Consume()")

	producer := t.data.GetProducerId(options.ProducerId)
	if producer == nil {
		return nil, fmt.Errorf("%w: Producer with id %q not found", ErrNotFound, options.ProducerId)
	}
	var rtpParameters *RtpParameters

	if t.Type() == TransportPipe {
		rtpParameters = getPipeConsumerRtpParameters(
			producer.ConsumableRtpParameters(),
			t.data.Rtx,
		)
	} else {
		var (
			enableRtx = unref(options.EnableRtx, true)
			err       error
		)
		enableMid := !options.Pipe || options.Mid != ""
		rtpParameters, err = getConsumerRtpParameters(
			producer.ConsumableRtpParameters(), options.RtpCapabilities, options.Pipe, enableMid, enableRtx, t.data.EnableBwe)
		if err != nil {
			return nil, err
		}
		if enableMid {
			if len(options.Mid) > 0 {
				rtpParameters.Mid = options.Mid
			} else {
				rtpParameters.Mid = t.nextMidString()
			}
		}
	}

	consumerId := UUID(ConsumerIDPrefix)
	typ := orElse(options.Pipe || t.Type() == TransportPipe, ConsumerPipe, ConsumerType(producer.Type()))

	msg, err := t.channel.Request(ctx, &FbsChannel.ChannelRequestT{
		HandlerId: t.Id(),
		Body: &FbsChannel.ChannelRequestBodyT{
			Type: FbsChannel.ChannelRequestBodyTransportConsume,
			Value: &FbsRTC.TransportConsumeRequestT{
				ConsumerId:             consumerId,
				ProducerId:             producer.Id(),
				Kind:                   FbsRTPTypes.EnumValuesMediaKind[strings.ToUpper(string(producer.Kind()))],
				Type:                   FbsRTPTypes.EnumValuesRtpParametersType[strings.ToUpper(string(typ))],
				Paused:                 options.Paused,
				RtpParameters:          convertRtpParameters(rtpParameters),
				ConsumableRtpEncodings: collect(producer.ConsumableRtpParameters().Encodings, convertRtpEncodingParameters),
				PreferredLayers: ifElse(options.PreferredLayers != nil, func() *FbsRTC.ConsumerLayersT {
					return &FbsRTC.ConsumerLayersT{
						SpatialLayer:  options.PreferredLayers.SpatialLayer,
						TemporalLayer: options.PreferredLayers.TemporalLayer,
					}
				}),
				IgnoreDtx: options.IgnoreDtx,
			},
		},
	})
	if err != nil {
		return nil, err
	}
	result := msg.(*FbsRTC.TransportConsumeResponseT)
	var score ConsumerScore
	if t.Type() == TransportPipe {
		score = ConsumerScore{
			Score:          10,
			ProducerScore:  10,
			ProducerScores: []int{},
		}
	} else {
		score = ConsumerScore{
			Score:         int(result.Score.Score),
			ProducerScore: int(result.Score.ProducerScore),
			ProducerScores: collect(result.Score.ProducerScores, func(v byte) int {
				return int(v)
			}),
		}
	}
	data := &consumerData{
		TransportId:    t.Id(),
		ConsumerId:     consumerId,
		ProducerId:     producer.Id(),
		Kind:           producer.Kind(),
		Type:           typ,
		RtpParameters:  rtpParameters,
		Paused:         result.Paused,
		ProducerPaused: result.ProducerPaused,
		Score:          score,
		PreferredLayers: ifElse(result.PreferredLayers != nil, func() *ConsumerLayers {
			return &ConsumerLayers{
				SpatialLayer:  result.PreferredLayers.SpatialLayer,
				TemporalLayer: result.PreferredLayers.TemporalLayer,
			}
		}),
		AppData: orElse(options.AppData != nil, options.AppData, H{}),
	}

	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return nil, ErrTransportClosed
	}

	consumer := newConsumer(t.channel, t.logger, data)

	t.consumers.Store(consumer.Id(), consumer)
	safeCall(t.data.OnAddConsumer, consumer)

	consumer.OnClose(func(ctx context.Context) {
		t.consumers.Delete(consumer.Id())
		safeCall(t.data.OnRemoveConsumer, consumer)
	})

	// producer state may change before consumer created.
	if producer.Closed() {
		t.mu.Unlock()
		consumer.CloseContext(ctx)
		return nil, errors.New("original Producer closed")
	}
	// sync producer state.
	consumer.syncProducer(producer)

	listeners := t.newConsumerListeners.list()

	t.mu.Unlock()

	for _, listener := range listeners {
		listener(ctx, consumer)
	}

	return consumer, nil
}

// ProduceData creates a DataProducer.
func (t *Transport) ProduceData(options *DataProducerOptions) (*DataProducer, error) {
	return t.ProduceDataContext(context.Background(), options)
}

func (t *Transport) ProduceDataContext(ctx context.Context, options *DataProducerOptions) (*DataProducer, error) {
	t.logger.DebugContext(ctx, "ProduceData()")

	id := options.Id

	if len(id) > 0 {
		if t.data.GetDataProducerId(id) != nil {
			return nil, fmt.Errorf(`a DataProducer with same id "%s" already exists`, id)
		}
	} else {
		id = UUID(DataProducerIDPrefix)
	}

	sctpStreamParameters := clone(options.SctpStreamParameters)
	typ := DataProducerDirect

	if t.Type() != TransportDirect {
		typ = DataProducerSctp
		if err := validateSctpStreamParameters(sctpStreamParameters); err != nil {
			return nil, err
		}
	}
	data := &dataProducerData{
		TransportId:          t.Id(),
		DataProducerId:       id,
		Type:                 typ,
		SctpStreamParameters: sctpStreamParameters,
		Label:                options.Label,
		Protocol:             options.Protocol,
		Paused:               options.Paused,
		AppData:              orElse(options.AppData != nil, options.AppData, H{}),
	}
	_, err := t.channel.Request(ctx, &FbsChannel.ChannelRequestT{
		HandlerId: t.Id(),
		Body: &FbsChannel.ChannelRequestBodyT{
			Type: FbsChannel.ChannelRequestBodyTransportProduceData,
			Value: &FbsRTC.TransportProduceDataRequestT{
				DataProducerId: data.DataProducerId,
				Type:           FbsDataProducerTypes.EnumValuesType[strings.ToUpper(string(data.Type))],
				SctpStreamParameters: ifElse(sctpStreamParameters != nil, func() *FbsSCTPTypes.SctpStreamParametersT {
					return &FbsSCTPTypes.SctpStreamParametersT{
						StreamId:          sctpStreamParameters.StreamId,
						Ordered:           sctpStreamParameters.Ordered,
						MaxPacketLifeTime: sctpStreamParameters.MaxPacketLifeTime,
						MaxRetransmits:    sctpStreamParameters.MaxRetransmits,
					}
				}),
				Label:    data.Label,
				Protocol: data.Protocol,
				Paused:   options.Paused,
			},
		},
	})
	if err != nil {
		return nil, err
	}

	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return nil, ErrTransportClosed
	}

	dataProducer := newDataProducer(t.channel, t.logger, data)

	t.dataProducers.Store(dataProducer.Id(), dataProducer)
	safeCall(t.data.OnAddDataProducer, dataProducer)

	dataProducer.OnClose(func(ctx context.Context) {
		t.dataProducers.Delete(dataProducer.Id())
		safeCall(t.data.OnRemoveDataProducer, dataProducer)
	})

	listeners := t.newDataProducerListeners.list()

	t.mu.Unlock()

	for _, listener := range listeners {
		listener(ctx, dataProducer)
	}

	return dataProducer, nil
}

// ConsumeData creates a DataConsumer.
func (t *Transport) ConsumeData(options *DataConsumerOptions) (*DataConsumer, error) {
	return t.ConsumeDataContext(context.Background(), options)
}

func (t *Transport) ConsumeDataContext(ctx context.Context, options *DataConsumerOptions) (*DataConsumer, error) {
	t.logger.DebugContext(ctx, "ConsumeData()")

	dataProducer := t.data.GetDataProducerId(options.DataProducerId)
	if dataProducer == nil {
		return nil, fmt.Errorf("%w: DataProducer with id %q not found", ErrNotFound, options.DataProducerId)
	}
	var (
		typ                  = DataConsumerDirect
		sctpStreamId         uint16
		sctpStreamParameters *SctpStreamParameters
	)

	if t.Type() != TransportDirect {
		typ = DataConsumerSctp
		var err error
		if sctpStreamId, err = t.getNextSctpStreamId(); err != nil {
			return nil, err
		}
		if sctpStreamParameters = dataProducer.SctpStreamParameters(); sctpStreamParameters == nil {
			sctpStreamParameters = &SctpStreamParameters{
				StreamId: sctpStreamId,
				Ordered:  ref(true),
			}
		} else {
			sctpStreamParameters.StreamId = sctpStreamId
		}
		// Override if given.
		if ordered := options.Ordered; ordered != nil {
			sctpStreamParameters.Ordered = ordered
			if *ordered {
				sctpStreamParameters.MaxPacketLifeTime = nil
				sctpStreamParameters.MaxRetransmits = nil
			}
		}
		// maxPacketLifeTime and maxRetransmits require an unordered stream.
		if !unref(options.Ordered) &&
			(options.MaxPacketLifeTime > 0 || options.MaxRetransmits > 0) {
			sctpStreamParameters.Ordered = ref(false)
			if maxPacketLifeTime := options.MaxPacketLifeTime; maxPacketLifeTime > 0 {
				sctpStreamParameters.MaxPacketLifeTime = &maxPacketLifeTime
			}
			if maxRetransmits := options.MaxRetransmits; maxRetransmits > 0 {
				sctpStreamParameters.MaxRetransmits = &maxRetransmits
			}
		}
	}

	dataConsumerId := UUID(DataConsumerIDPrefix)

	_, err := t.channel.Request(ctx, &FbsChannel.ChannelRequestT{
		HandlerId: t.Id(),
		Body: &FbsChannel.ChannelRequestBodyT{
			Type: FbsChannel.ChannelRequestBodyTransportConsumeData,
			Value: &FbsRTC.TransportConsumeDataRequestT{
				DataConsumerId: dataConsumerId,
				DataProducerId: dataProducer.Id(),
				Type:           FbsDataConsumerTypes.EnumValuesType[strings.ToUpper(string(typ))],
				SctpStreamParameters: ifElse(sctpStreamParameters != nil, func() *FbsSCTPTypes.SctpStreamParametersT {
					return &FbsSCTPTypes.SctpStreamParametersT{
						StreamId:          sctpStreamParameters.StreamId,
						Ordered:           sctpStreamParameters.Ordered,
						MaxPacketLifeTime: sctpStreamParameters.MaxPacketLifeTime,
						MaxRetransmits:    sctpStreamParameters.MaxRetransmits,
					}
				}),
				Label:       dataProducer.Label(),
				Protocol:    dataProducer.Protocol(),
				Paused:      options.Paused,
				Subchannels: options.Subchannels,
			},
		},
	})
	if err != nil {
		if typ == DataConsumerSctp {
			t.streamIds.Delete(sctpStreamId)
		}
		return nil, err
	}

	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		if typ == DataConsumerSctp {
			t.streamIds.Delete(sctpStreamId)
		}
		return nil, ErrTransportClosed
	}

	data := &dataconsumerData{
		TransportId:          t.Id(),
		DataConsumerId:       dataConsumerId,
		DataProducerId:       options.DataProducerId,
		Type:                 typ,
		SctpStreamParameters: sctpStreamParameters,
		Label:                dataProducer.Label(),
		Protocol:             dataProducer.Protocol(),
		Paused:               options.Paused,
		DataProducerPaused:   dataProducer.Paused(),
		Subchannels:          options.Subchannels,
		AppData:              orElse(options.AppData != nil, options.AppData, H{}),
	}
	dataConsumer := newDataConsumer(t.channel, t.logger, data)

	t.dataConsumers.Store(dataConsumer.Id(), dataConsumer)
	safeCall(t.data.OnAddDataConsumer, dataConsumer)

	dataConsumer.OnClose(func(ctx context.Context) {
		if sctpStreamParameters != nil {
			t.streamIds.Delete(sctpStreamParameters.StreamId)
		}
		t.dataConsumers.Delete(dataConsumer.Id())
		safeCall(t.data.OnRemoveDataConsumer, dataConsumer)
	})

	// dataProducer state may change before dataConsumer created.
	if dataProducer.Closed() {
		t.mu.Unlock()
		dataConsumer.CloseContext(ctx)
		return nil, errors.New("original DataProducer closed")
	}
	// sync dataProducer state.
	dataConsumer.syncDataProducer(dataProducer)

	listeners := t.newDataConsumerListeners.list()

	t.mu.Unlock()

	for _, listener := range listeners {
		listener(ctx, dataConsumer)
	}

	return dataConsumer, nil
}

// OnNewConsumer adds a listener on the "newconsumer" event. Call the returned
// function to remove the listener again.
func (t *Transport) OnNewConsumer(listener func(context.Context, *Consumer)) (removeListener func()) {
	return addListener(&t.mu, &t.newConsumerListeners, listener)
}

// OnNewProducer adds a listener on the "newproducer" event. Call the returned
// function to remove the listener again.
func (t *Transport) OnNewProducer(listener func(context.Context, *Producer)) (removeListener func()) {
	return addListener(&t.mu, &t.newProducerListeners, listener)
}

// OnNewDataProducer adds a listener on the "newdataproducer" event. Call the
// returned function to remove the listener again.
func (t *Transport) OnNewDataProducer(listener func(context.Context, *DataProducer)) (removeListener func()) {
	return addListener(&t.mu, &t.newDataProducerListeners, listener)
}

// OnNewDataConsumer adds a listener on the "newdataconsumer" event. Call the
// returned function to remove the listener again.
func (t *Transport) OnNewDataConsumer(listener func(context.Context, *DataConsumer)) (removeListener func()) {
	return addListener(&t.mu, &t.newDataConsumerListeners, listener)
}

// OnTuple adds a listener on the "tuple" event. Call the returned function to
// remove the listener again.
func (t *Transport) OnTuple(listener func(TransportTuple)) (removeListener func()) {
	return addListener(&t.mu, &t.tupleListeners, listener)
}

// OnRtcpTuple adds a listener on the "rtcptuple" event. Call the returned
// function to remove the listener again.
func (t *Transport) OnRtcpTuple(listener func(TransportTuple)) (removeListener func()) {
	return addListener(&t.mu, &t.rtcpTupleListeners, listener)
}

// OnSctpStateChange adds a listener on the "sctpstatechange" event. Call the
// returned function to remove the listener again.
func (t *Transport) OnSctpStateChange(listener func(SctpState)) (removeListener func()) {
	return addListener(&t.mu, &t.sctpStateChangeListeners, listener)
}

// OnSctpNegotiatedCapabilities adds a listener on the "sctpnegotiatedcapabilities"
// event, emitted once the SCTP association has negotiated its capabilities with
// the remote endpoint. Call the returned function to remove the listener again.
func (t *Transport) OnSctpNegotiatedCapabilities(listener func(SctpNegotiatedCapabilities)) (removeListener func()) {
	return addListener(&t.mu, &t.sctpNegotiatedCapabilitiesListeners, listener)
}

// OnIceStateChange adds a listener on the "icestatechange" event. Call the
// returned function to remove the listener again.
func (t *Transport) OnIceStateChange(listener func(IceState)) (removeListener func()) {
	return addListener(&t.mu, &t.iceStateChangeListeners, listener)
}

// OnIceSelectedTupleChange adds a listener on the "iceselectedtuplechange" event.
// Call the returned function to remove the listener again.
func (t *Transport) OnIceSelectedTupleChange(listener func(TransportTuple)) (removeListener func()) {
	return addListener(&t.mu, &t.iceSelectedTupleChangeListeners, listener)
}

// OnDtlsStateChange adds a listener on the "dtlsstatechange" event. Call the
// returned function to remove the listener again.
func (t *Transport) OnDtlsStateChange(listener func(DtlsState)) (removeListener func()) {
	return addListener(&t.mu, &t.dtlsStateChangeListeners, listener)
}

// OnRtcp adds a listener on the "directtransport.rtcp" event. Call the returned
// function to remove the listener again.
func (t *Transport) OnRtcp(listener func(data []byte)) (removeListener func()) {
	return addListener(&t.mu, &t.rtcpListeners, listener)
}

// OnTrace adds a listener on the "trace" event. Call the returned function to
// remove the listener again.
func (t *Transport) OnTrace(listener func(trace *TransportTraceEventData)) (removeListener func()) {
	return addListener(&t.mu, &t.traceListeners, listener)
}

// OnRouterClosed adds a listener on the "routerclosed" event. Call the returned
// function to remove the listener again.
func (t *Transport) OnRouterClosed(listener func(ctx context.Context)) (removeListener func()) {
	return addListener(&t.mu, &t.routerCloseListeners, listener)
}

func (t *Transport) handleWorkerNotifications() {
	t.sub = t.channel.Subscribe(t.Id(), func(ctx context.Context, notification *FbsChannel.ChannelNotificationT) {
		switch event, body := notification.Body.Type, notification.Body; event {
		case FbsChannel.ChannelNotificationBodyPlainTransportTuple:
			notification := body.Value.(*FbsRTC.PlainTransportTupleNotificationT)
			tuple := *parseTransportTuple(notification.Tuple)

			t.mu.Lock()
			t.data.plainTransportData.Tuple = tuple
			listeners := t.tupleListeners.list()
			t.mu.Unlock()

			for _, listener := range listeners {
				listener(tuple)
			}

		case FbsChannel.ChannelNotificationBodyPlainTransportRtcpTuple:
			notification := body.Value.(*FbsRTC.PlainTransportRtcpTupleNotificationT)
			rtcpTuple := *parseTransportTuple(notification.Tuple)

			t.mu.Lock()
			t.data.plainTransportData.RtcpTuple = &rtcpTuple
			listeners := t.rtcpTupleListeners.list()
			t.mu.Unlock()

			for _, listener := range listeners {
				listener(rtcpTuple)
			}

		case FbsChannel.ChannelNotificationBodyTransportSctpStateChange:
			notification := body.Value.(*FbsRTC.TransportSctpStateChangeNotificationT)
			state := SctpState(strings.ToLower(notification.SctpState.String()))

			t.mu.Lock()
			t.data.setSctpState(state)
			listeners := t.sctpStateChangeListeners.list()
			t.mu.Unlock()

			for _, listener := range listeners {
				listener(state)
			}

		case FbsChannel.ChannelNotificationBodyTransportSctpNegotiatedCapabilities:
			notification := body.Value.(*FbsRTC.TransportSctpNegotiatedCapabilitiesNotificationT)
			capabilities := parseSctpNegotiatedCapabilities(notification.NegotiatedCapabilities)

			t.mu.Lock()
			t.setSctpNegotiatedCapabilities(capabilities)
			listeners := t.sctpNegotiatedCapabilitiesListeners.list()
			t.mu.Unlock()

			if capabilities != nil {
				for _, listener := range listeners {
					listener(*capabilities)
				}
			}

		case FbsChannel.ChannelNotificationBodyWebRtcTransportIceStateChange:
			notification := body.Value.(*FbsRTC.WebRtcTransportIceStateChangeNotificationT)
			state := IceState(strings.ToLower(notification.IceState.String()))

			t.mu.Lock()
			t.data.webRtcTransportData.IceState = state
			listeners := t.iceStateChangeListeners.list()
			t.mu.Unlock()

			for _, listener := range listeners {
				listener(state)
			}

		case FbsChannel.ChannelNotificationBodyWebRtcTransportIceSelectedTupleChange:
			notification := body.Value.(*FbsRTC.WebRtcTransportIceSelectedTupleChangeNotificationT)
			tuple := *parseTransportTuple(notification.Tuple)

			t.mu.Lock()
			t.data.webRtcTransportData.IceSelectedTuple = &tuple
			listeners := t.iceSelectedTupleChangeListeners.list()
			t.mu.Unlock()

			for _, listener := range listeners {
				listener(tuple)
			}

		case FbsChannel.ChannelNotificationBodyWebRtcTransportDtlsStateChange:
			notification := body.Value.(*FbsRTC.WebRtcTransportDtlsStateChangeNotificationT)
			state := DtlsState(strings.ToLower(notification.DtlsState.String()))

			t.mu.Lock()
			t.data.webRtcTransportData.DtlsState = state
			listeners := t.dtlsStateChangeListeners.list()
			t.mu.Unlock()

			for _, listener := range listeners {
				listener(state)
			}

		case FbsChannel.ChannelNotificationBodyDirectTransportRtcp:
			notification := body.Value.(*FbsRTC.DirectTransportRtcpNotificationT)
			rtcpPacket := notification.Data

			t.mu.RLock()
			listeners := t.rtcpListeners.list()
			t.mu.RUnlock()

			for _, listener := range listeners {
				listener(rtcpPacket)
			}

		case FbsChannel.ChannelNotificationBodyTransportTrace:
			notification := body.Value.(*FbsRTC.TransportTraceNotificationT)
			trace := &TransportTraceEventData{
				Type:      TransportTraceEventType(strings.ToLower(notification.Type.String())),
				Timestamp: notification.Timestamp,
				Direction: orElse(notification.Direction == FbsTransportTypes.TraceDirectionDIRECTION_IN, "in", "out"),
			}
			switch notification.Info.Type {
			case FbsRTC.TransportTraceInfoTransportBweTraceInfo:
				info := notification.Info.Value.(*FbsRTC.TransportBweTraceInfoT)
				trace.Info = H{
					"desiredBitrate":   info.DesiredBitrate,
					"minBitrate":       info.MinBitrate,
					"maxBitrate":       info.MaxBitrate,
					"availableBitrate": info.AvailableBitrate,
				}
			case FbsRTC.TransportTraceInfoTransportProbationTraceInfo:
				info := notification.Info.Value.(*FbsRTC.TransportProbationTraceInfoT)
				trace.Info = parseRtpPacketDump(info.RtpPacket)
			}

			t.mu.RLock()
			listeners := t.traceListeners.list()
			t.mu.RUnlock()

			for _, listener := range listeners {
				listener(trace)
			}

		default:
			t.logger.Warn("ignoring unknown event in channel listener", "event", event)
		}
	})
}

func (t *Transport) nextMidString() string {
	for {
		val := atomic.AddUint32(&t.nextMid, 1) - 1
		// We use up to 8 bytes for MID (string).
		if val < 100_000_000 {
			return strconv.Itoa(int(val))
		}
		// Reset to 0 only if nextMid == val+1 (CAS ensures we don't race)
		if atomic.CompareAndSwapUint32(&t.nextMid, val+1, 0) {
			return "0"
		}
		// CAS failed — try again
	}
}

// maxSctpStreams is the maximum number of streams in a SCTP association.
const maxSctpStreams = 65535

func (t *Transport) getNextSctpStreamId() (uint16, error) {
	if t.getSctpParameters() == nil {
		return 0, errors.New("missing sctpParameters")
	}

	t.sctpStreamMu.Lock()
	defer t.sctpStreamMu.Unlock()

	// The SCTP association may be connected after having created many DataConsumers, so some of
	// them could have exceeded the negotiated number of outgoing streams.
	if capabilities := t.SctpNegotiatedCapabilities(); capabilities != nil &&
		uint32(t.nextSctpStreamId)+1 > uint32(capabilities.NegotiatedMaxOutboundStreams) {
		t.nextSctpStreamId = 0
	}

	for i := uint32(0); i < maxSctpStreams; i++ {
		streamId := uint16((uint32(t.nextSctpStreamId) + i) % maxSctpStreams)
		if _, ok := t.streamIds.LoadOrStore(streamId, struct{}{}); !ok {
			t.nextSctpStreamId = streamId + 1
			return streamId, nil
		}
	}
	return 0, errors.New("no sctpStreamId available")
}

func (t *Transport) getSctpParameters() *SctpParameters {
	return t.data.sctpParameters()
}

// SctpNegotiatedCapabilities returns the SCTP capabilities negotiated with the remote endpoint,
// or nil if the SCTP association is not connected yet.
func (t *Transport) SctpNegotiatedCapabilities() *SctpNegotiatedCapabilities {
	t.mu.RLock()
	defer t.mu.RUnlock()

	if capabilities := t.getSctpNegotiatedCapabilities(); capabilities != nil {
		return ref(*capabilities)
	}
	return nil
}

func (t *Transport) getSctpNegotiatedCapabilities() *SctpNegotiatedCapabilities {
	return t.data.sctpNegotiatedCapabilities()
}

func (t *Transport) setSctpNegotiatedCapabilities(capabilities *SctpNegotiatedCapabilities) {
	t.data.setSctpNegotiatedCapabilities(capabilities)
}

func (t *Transport) routerClosed(ctx context.Context) {
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return
	}
	t.closed = true
	listeners := t.routerCloseListeners.list()
	t.mu.Unlock()
	t.logger.DebugContext(ctx, "routerClosed()")

	for _, listener := range listeners {
		listener(ctx)
	}

	t.cleanupAfterClosed(ctx)
}

func (t *Transport) listenServerClosed(ctx context.Context) {
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return
	}
	t.closed = true
	t.mu.Unlock()

	t.cleanupAfterClosed(ctx)
}

func (t *Transport) cleanupAfterClosed(ctx context.Context) {
	var children []interface{ transportClosed(ctx context.Context) }

	t.producers.Range(func(key, value any) bool {
		children = append(children, value.(*Producer))
		t.producers.Delete(key)
		return true
	})
	t.consumers.Range(func(key, value any) bool {
		children = append(children, value.(*Consumer))
		t.consumers.Delete(key)
		return true
	})
	t.dataProducers.Range(func(key, value any) bool {
		children = append(children, value.(*DataProducer))
		t.dataProducers.Delete(key)
		return true
	})
	t.dataConsumers.Range(func(key, value any) bool {
		children = append(children, value.(*DataConsumer))
		t.dataConsumers.Delete(key)
		return true
	})

	for _, child := range children {
		child.transportClosed(ctx)
	}

	t.sub.Unsubscribe()
	t.notifyClosed(ctx)
}
