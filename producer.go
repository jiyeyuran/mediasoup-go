package mediasoup

import (
	"context"
	"log/slog"
	"strings"

	FbsChannel "github.com/jiyeyuran/mediasoup-go/v3/internal/FBS/Channel"
	FbsRTC "github.com/jiyeyuran/mediasoup-go/v3/internal/FBS/RTC"
	FbsProducerTypes "github.com/jiyeyuran/mediasoup-go/v3/internal/FBS/RTC/ProducerTypes"
	"github.com/jiyeyuran/mediasoup-go/v3/internal/channel"
)

type producerData struct {
	TransportId             string
	ProducerId              string
	Kind                    MediaKind
	Type                    ProducerType
	RtpParameters           *RtpParameters
	ConsumableRtpParameters *RtpParameters
	AppData                 H
	// changable fields
	Paused bool
}

type Producer struct {
	baseListener

	channel                         *channel.Channel
	logger                          *slog.Logger
	data                            *producerData
	score                           []ProducerScore
	closed                          bool
	pauseListeners                  listenerList[func(context.Context)]
	resumeListeners                 listenerList[func(context.Context)]
	transportCloseListeners         listenerList[func(context.Context)]
	scoreListeners                  listenerList[func([]ProducerScore)]
	videoOrientationChangeListeners listenerList[func(ProducerVideoOrientation)]
	traceListeners                  listenerList[func(ProducerTraceEventData)]
	sub                             *channel.Subscription
}

func newProducer(channel *channel.Channel, logger *slog.Logger, data *producerData) *Producer {
	p := &Producer{
		channel: channel,
		data:    data,
		logger:  logger.With("producerId", data.ProducerId),
	}
	p.handleWorkerNotifications()
	return p
}

// Id returns producer id.
func (p *Producer) Id() string {
	return p.data.ProducerId
}

// Kind returns media kind.
func (p *Producer) Kind() MediaKind {
	return p.data.Kind
}

// RtpParameters returns RTP parameters.
func (p *Producer) RtpParameters() *RtpParameters {
	return p.data.RtpParameters
}

// Type returns producer type.
func (p *Producer) Type() ProducerType {
	return p.data.Type
}

// ConsumableRtpParameters returns consumable RTP parameters.
func (p *Producer) ConsumableRtpParameters() *RtpParameters {
	return p.data.ConsumableRtpParameters
}

// Paused returns whether the Producer is paused.
func (p *Producer) Paused() bool {
	p.mu.RLock()
	defer p.mu.RUnlock()

	return p.data.Paused
}

// Score returns producer score list.
func (p *Producer) Score() []ProducerScore {
	p.mu.RLock()
	defer p.mu.RUnlock()

	return p.score
}

// AppData returns app custom data.
func (p *Producer) AppData() H {
	return p.data.AppData
}

// Closed returns whether the Producer is closed.
func (p *Producer) Closed() bool {
	p.mu.RLock()
	defer p.mu.RUnlock()

	return p.closed
}

// Close the producer.
func (p *Producer) Close() error {
	return p.CloseContext(context.Background())
}

func (p *Producer) CloseContext(ctx context.Context) error {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil
	}
	p.logger.DebugContext(ctx, "Close()")

	_, err := p.channel.Request(ctx, &FbsChannel.ChannelRequestT{
		HandlerId: p.data.TransportId,
		Body: &FbsChannel.ChannelRequestBodyT{
			Type: FbsChannel.ChannelRequestBodyTransportCloseProducer,
			Value: &FbsRTC.TransportCloseProducerRequestT{
				ProducerId: p.Id(),
			},
		},
	})
	if err != nil {
		p.mu.Unlock()
		return err
	}
	p.closed = true
	p.mu.Unlock()

	p.cleanupAfterClosed(ctx)
	return nil
}

// Dump producer.
func (p *Producer) Dump() (*ProducerDump, error) {
	return p.DumpContext(context.Background())
}

func (p *Producer) DumpContext(ctx context.Context) (*ProducerDump, error) {
	p.logger.DebugContext(ctx, "Dump()")

	msg, err := p.channel.Request(ctx, &FbsChannel.ChannelRequestT{
		HandlerId: p.Id(),
		Body: &FbsChannel.ChannelRequestBodyT{
			Type:  FbsChannel.ChannelRequestBodyProducerDump,
			Value: &FbsRTC.ProducerDumpRequestT{},
		},
	})
	if err != nil {
		return nil, err
	}
	resp := msg.(*FbsRTC.ProducerDumpT)
	dump := &ProducerDump{
		Id:            resp.Id,
		Kind:          MediaKind(strings.ToLower(resp.Kind.String())),
		Type:          ProducerType(strings.ToLower(resp.Type.String())),
		RtpParameters: parseRtpParameters(resp.RtpParameters),
		RtpMapping: &RtpMapping{
			Codecs: collect(resp.RtpMapping.Codecs, func(codec *FbsRTC.ProducerRtpCodecMappingT) *RtpMappingCodec {
				return &RtpMappingCodec{
					PayloadType:       codec.PayloadType,
					MappedPayloadType: codec.MappedPayloadType,
				}
			}),
			Encodings: collect(resp.RtpMapping.Encodings, func(encoding *FbsRTC.ProducerRtpEncodingMappingT) *RtpMappingEncoding {
				return &RtpMappingEncoding{
					Rid:        encoding.Rid,
					Ssrc:       encoding.Ssrc,
					MappedSsrc: encoding.MappedSsrc,
				}
			}),
		},
		RtpStreams: collect(resp.RtpStreams, parseRtpStreamDump),
		TraceEventTypes: collect(resp.TraceEventTypes, func(typ FbsProducerTypes.TraceEventType) ProducerTraceEventType {
			return ProducerTraceEventType(strings.ToLower(typ.String()))
		}),
		Paused: resp.Paused,
	}
	return dump, nil
}

// GetStats returns producer stats.
func (p *Producer) GetStats() ([]Stats, error) {
	return p.GetStatsContext(context.Background())
}

func (p *Producer) GetStatsContext(ctx context.Context) ([]Stats, error) {
	p.logger.DebugContext(ctx, "GetStats()")

	msg, err := p.channel.Request(ctx, &FbsChannel.ChannelRequestT{
		Body: &FbsChannel.ChannelRequestBodyT{
			Type:  FbsChannel.ChannelRequestBodyProducerGetStats,
			Value: &FbsRTC.ProducerGetStatsRequestT{},
		},
		HandlerId: p.Id(),
	})
	if err != nil {
		return nil, err
	}
	return parseStats(msg.(*FbsRTC.StatsCollectorGetStatsResponseT)), nil
}

// Pause the producer.
func (p *Producer) Pause() error {
	return p.PauseContext(context.Background())
}

func (p *Producer) PauseContext(ctx context.Context) error {
	p.logger.DebugContext(ctx, "Pause()")

	p.mu.Lock()

	_, err := p.channel.Request(ctx, &FbsChannel.ChannelRequestT{
		Body: &FbsChannel.ChannelRequestBodyT{
			Type:  FbsChannel.ChannelRequestBodyProducerPause,
			Value: &FbsRTC.ProducerPauseRequestT{},
		},
		HandlerId: p.Id(),
	})
	if err != nil {
		p.mu.Unlock()
		return err
	}
	wasPaused := p.data.Paused
	listeners := p.pauseListeners.list()
	p.data.Paused = true
	p.mu.Unlock()

	if !wasPaused {
		for _, listener := range listeners {
			listener(ctx)
		}
	}

	return err
}

// Resume the producer.
func (p *Producer) Resume() error {
	return p.ResumeContext(context.Background())
}

func (p *Producer) ResumeContext(ctx context.Context) error {
	p.logger.DebugContext(ctx, "Resume()")

	p.mu.Lock()

	_, err := p.channel.Request(ctx, &FbsChannel.ChannelRequestT{
		Body: &FbsChannel.ChannelRequestBodyT{
			Type:  FbsChannel.ChannelRequestBodyProducerResume,
			Value: &FbsRTC.ProducerResumeRequestT{},
		},
		HandlerId: p.Id(),
	})
	if err != nil {
		p.mu.Unlock()
		return err
	}
	wasPaused := p.data.Paused
	listeners := p.resumeListeners.list()
	p.data.Paused = false

	p.mu.Unlock()

	if wasPaused {
		for _, listener := range listeners {
			listener(ctx)
		}
	}

	return err
}

// EnableTraceEvent enable "trace" event.
func (p *Producer) EnableTraceEvent(events []ProducerTraceEventType) error {
	return p.EnableTraceEventContext(context.Background(), events)
}

func (p *Producer) EnableTraceEventContext(ctx context.Context, events []ProducerTraceEventType) error {
	p.logger.DebugContext(ctx, "EnableTraceEvent()")

	events = filter(events, func(typ ProducerTraceEventType) bool {
		_, ok := FbsProducerTypes.EnumValuesTraceEventType[strings.ToUpper(string(typ))]
		return ok
	})

	_, err := p.channel.Request(ctx, &FbsChannel.ChannelRequestT{
		HandlerId: p.Id(),
		Body: &FbsChannel.ChannelRequestBodyT{
			Type: FbsChannel.ChannelRequestBodyProducerEnableTraceEvent,
			Value: &FbsRTC.ProducerEnableTraceEventRequestT{
				Events: collect(events, func(typ ProducerTraceEventType) FbsProducerTypes.TraceEventType {
					return FbsProducerTypes.EnumValuesTraceEventType[strings.ToUpper(string(typ))]
				}),
			},
		},
	})
	return err
}

// Send RTP packet (just valid for Producers created on a DirectTransport).
func (p *Producer) Send(rtpPacket []byte) error {
	return p.SendContext(context.Background(), rtpPacket)
}

func (p *Producer) SendContext(ctx context.Context, rtpPacket []byte) error {
	p.logger.DebugContext(ctx, "Send()")

	return p.channel.Notify(ctx, &FbsChannel.ChannelNotificationT{
		HandlerId: p.Id(),
		Body: &FbsChannel.ChannelNotificationBodyT{
			Type: FbsChannel.ChannelNotificationBodyProducerSend,
			Value: &FbsRTC.ProducerSendNotificationT{
				Data: rtpPacket,
			},
		},
	})
}

// OnPause adds a listener on the "pause" event. Call the returned function to
// remove the listener again.
func (p *Producer) OnPause(listener func(ctx context.Context)) (removeListener func()) {
	return addListener(&p.mu, &p.pauseListeners, listener)
}

// OnResume adds a listener on the "resume" event. Call the returned function to
// remove the listener again.
func (p *Producer) OnResume(listener func(ctx context.Context)) (removeListener func()) {
	return addListener(&p.mu, &p.resumeListeners, listener)
}

// OnTransportClosed adds a listener on the "transportclosed" event. Call the
// returned function to remove the listener again.
func (p *Producer) OnTransportClosed(listener func(ctx context.Context)) (removeListener func()) {
	return addListener(&p.mu, &p.transportCloseListeners, listener)
}

// OnScore adds a listener on the "score" event. Call the returned function to
// remove the listener again.
func (p *Producer) OnScore(listener func(score []ProducerScore)) (removeListener func()) {
	return addListener(&p.mu, &p.scoreListeners, listener)
}

// OnVideoOrientationChange adds a listener on the "videoorientationchange"
// event. Call the returned function to remove the listener again.
func (p *Producer) OnVideoOrientationChange(listener func(videoOrientation ProducerVideoOrientation)) (removeListener func()) {
	return addListener(&p.mu, &p.videoOrientationChangeListeners, listener)
}

// OnTrace adds a listener on the "trace" event. Call the returned function to
// remove the listener again.
func (p *Producer) OnTrace(listener func(trace ProducerTraceEventData)) (removeListener func()) {
	return addListener(&p.mu, &p.traceListeners, listener)
}

func (p *Producer) handleWorkerNotifications() {
	p.sub = p.channel.Subscribe(p.Id(), func(ctx context.Context, notification *FbsChannel.ChannelNotificationT) {
		switch event, body := notification.Body.Type, notification.Body; event {
		case FbsChannel.ChannelNotificationBodyProducerScore:
			Notification := body.Value.(*FbsRTC.ProducerScoreNotificationT)
			scores := collect(Notification.Scores, func(score *FbsRTC.ProducerScoreT) ProducerScore {
				return ProducerScore{
					EncodingIdx: score.EncodingIdx,
					Rid:         score.Rid,
					Ssrc:        score.Ssrc,
					Score:       score.Score,
				}
			})

			p.mu.Lock()
			p.score = scores
			listeners := p.scoreListeners.list()
			p.mu.Unlock()

			for _, listener := range listeners {
				listener(scores)
			}

		case FbsChannel.ChannelNotificationBodyProducerVideoOrientationChange:
			notification := body.Value.(*FbsRTC.ProducerVideoOrientationChangeNotificationT)
			videoOrientation := ProducerVideoOrientation{
				Camera:   notification.Camera,
				Flip:     notification.Flip,
				Rotation: notification.Rotation,
			}

			p.mu.RLock()
			listeners := p.videoOrientationChangeListeners.list()
			p.mu.RUnlock()

			for _, listener := range listeners {
				listener(videoOrientation)
			}

		case FbsChannel.ChannelNotificationBodyProducerTrace:
			notification := body.Value.(*FbsRTC.ProducerTraceNotificationT)
			trace := ProducerTraceEventData{
				Type:      ProducerTraceEventType(strings.ToLower(notification.Type.String())),
				Timestamp: notification.Timestamp,
				Direction: orElse(notification.Direction == FbsProducerTypes.TraceDirectionDIRECTION_IN, "in", "out"),
				Info:      parseProducerTraceInfo(notification.Info),
			}

			p.mu.RLock()
			listeners := p.traceListeners.list()
			p.mu.RUnlock()

			for _, listener := range listeners {
				listener(trace)
			}

		default:
			p.logger.Warn("ignoring unknown event", "event", event.String())
		}
	})
}

// transportClosed is called when transport closed.
func (p *Producer) transportClosed(ctx context.Context) {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.closed = true
	listeners := p.transportCloseListeners.list()
	p.mu.Unlock()
	p.logger.DebugContext(ctx, "transportClosed()")

	for _, listener := range listeners {
		listener(ctx)
	}

	p.cleanupAfterClosed(ctx)
}

func (p *Producer) cleanupAfterClosed(ctx context.Context) {
	p.sub.Unsubscribe()
	p.notifyClosed(ctx)
}

func (p *Producer) syncState(ctx context.Context, other *Producer) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.data.Paused != other.Paused() {
		if p.data.Paused {
			return other.PauseContext(ctx)
		} else {
			return other.ResumeContext(ctx)
		}
	}

	return nil
}

func parseProducerTraceInfo(info *FbsRTC.ProducerTraceInfoT) any {
	switch info.Type {
	case FbsRTC.ProducerTraceInfoProducerRtpTraceInfo:
		value := info.Value.(*FbsRTC.ProducerRtpTraceInfoT)
		return &RtpTraceInfo{
			RtpPacket: ref(RtpPacketDump(*value.RtpPacket)),
			IsRtx:     value.IsRtx,
		}

	case FbsRTC.ProducerTraceInfoProducerKeyFrameTraceInfo:
		value := info.Value.(*FbsRTC.ProducerKeyFrameTraceInfoT)
		return &KeyFrameTraceInfo{
			RtpPacket: ref(RtpPacketDump(*value.RtpPacket)),
			IsRtx:     value.IsRtx,
		}

	case FbsRTC.ProducerTraceInfoProducerFirTraceInfo:
		value := info.Value.(*FbsRTC.ProducerFirTraceInfoT)
		return &FirTraceInfo{
			Ssrc: value.Ssrc,
		}

	case FbsRTC.ProducerTraceInfoProducerPliTraceInfo:
		value := info.Value.(*FbsRTC.ProducerPliTraceInfoT)
		return &PliTraceInfo{
			Ssrc: value.Ssrc,
		}

	case FbsRTC.ProducerTraceInfoProducerSrTraceInfo:
		value := info.Value.(*FbsRTC.ProducerSrTraceInfoT)
		return ref(*value)

	default:
		return nil
	}
}
