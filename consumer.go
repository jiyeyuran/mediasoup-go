package mediasoup

import (
	"context"
	"log/slog"
	"strings"

	FbsChannel "github.com/jiyeyuran/mediasoup-go/v3/internal/FBS/Channel"
	FbsRTC "github.com/jiyeyuran/mediasoup-go/v3/internal/FBS/RTC"
	FbsConsumerTypes "github.com/jiyeyuran/mediasoup-go/v3/internal/FBS/RTC/ConsumerTypes"
	FbsRTP "github.com/jiyeyuran/mediasoup-go/v3/internal/FBS/RTC/RTP"
	"github.com/jiyeyuran/mediasoup-go/v3/internal/channel"
)

type consumerData struct {
	TransportId   string
	ConsumerId    string
	ProducerId    string
	Kind          MediaKind
	Type          ConsumerType
	RtpParameters *RtpParameters
	AppData       H

	// changable fields
	Paused          bool
	ProducerPaused  bool
	Score           ConsumerScore
	PreferredLayers *ConsumerLayers
}

type Consumer struct {
	baseListener

	channel                 *channel.Channel
	logger                  *slog.Logger
	data                    *consumerData
	priority                byte
	currentLayers           *ConsumerLayers // Current video layers (just for video with simulcast or SVC).
	closed                  bool
	pauseListeners          listenerList[func(ctx context.Context)]
	resumeListeners         listenerList[func(ctx context.Context)]
	producerCloseListeners  listenerList[func(ctx context.Context)]
	producerPauseListeners  listenerList[func(ctx context.Context)]
	producerResumeListeners listenerList[func(ctx context.Context)]
	transportCloseListeners listenerList[func(ctx context.Context)]
	scoreListeners          listenerList[func(score ConsumerScore)]
	layersChangeListeners   listenerList[func(layers *ConsumerLayers)]
	traceListeners          listenerList[func(trace ConsumerTraceEventData)]
	rtpListeners            listenerList[func(data []byte)]
	sub                     *channel.Subscription
}

func newConsumer(channel *channel.Channel, logger *slog.Logger, data *consumerData) *Consumer {
	c := &Consumer{
		channel:  channel,
		data:     data,
		logger:   logger.With("consumerId", data.ConsumerId),
		priority: 1,
	}
	c.handleWorkerNotifications()
	return c
}

// Id returns consumer id
func (c *Consumer) Id() string {
	return c.data.ConsumerId
}

// ProducerId returns associated Producer id.
func (c *Consumer) ProducerId() string {
	return c.data.ProducerId
}

// Kind returns media kind.
func (c *Consumer) Kind() MediaKind {
	return c.data.Kind
}

// RtpParameters returns RTP parameters.
func (c *Consumer) RtpParameters() *RtpParameters {
	return c.data.RtpParameters
}

// Type returns consumer type.
func (c *Consumer) Type() ConsumerType {
	return c.data.Type
}

// Paused returns whether the Consumer is paused.
func (c *Consumer) Paused() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return c.data.Paused
}

// ProducerPaused returns whether the associate Producer is paused.
func (c *Consumer) ProducerPaused() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return c.data.ProducerPaused
}

// Closed returns whether the Consumer is closed.
func (c *Consumer) Closed() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return c.closed
}

// Priority returns current priority.
func (c *Consumer) Priority() byte {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return c.priority
}

// Score returns consumer score with consumer and consumer keys.
func (c *Consumer) Score() ConsumerScore {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return c.data.Score
}

// PreferredLayers returns preferred video layers.
func (c *Consumer) PreferredLayers() *ConsumerLayers {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return c.data.PreferredLayers
}

// CurrentLayers returns current video layers.
func (c *Consumer) CurrentLayers() *ConsumerLayers {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return c.currentLayers
}

// AppData returns app custom data.
func (c *Consumer) AppData() H {
	return c.data.AppData
}

// Close the consumer.
func (c *Consumer) Close() error {
	return c.CloseContext(context.Background())
}

func (c *Consumer) CloseContext(ctx context.Context) error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil
	}
	c.logger.DebugContext(ctx, "Close()")

	_, err := c.channel.Request(ctx, &FbsChannel.ChannelRequestT{
		HandlerId: c.data.TransportId,
		Body: &FbsChannel.ChannelRequestBodyT{
			Type: FbsChannel.ChannelRequestBodyTransportCloseConsumer,
			Value: &FbsRTC.TransportCloseConsumerRequestT{
				ConsumerId: c.Id(),
			},
		},
	})
	if err != nil {
		c.mu.Unlock()
		return err
	}
	c.closed = true
	c.mu.Unlock()

	c.cleanupAfterClosed(ctx)

	return nil
}

// Dump Consumer.
func (c *Consumer) Dump() (*ConsumerDump, error) {
	return c.DumpContext(context.Background())
}

func (c *Consumer) DumpContext(ctx context.Context) (*ConsumerDump, error) {
	c.logger.DebugContext(ctx, "Dump()")

	msg, err := c.channel.Request(ctx, &FbsChannel.ChannelRequestT{
		HandlerId: c.Id(),
		Body: &FbsChannel.ChannelRequestBodyT{
			Type:  FbsChannel.ChannelRequestBodyConsumerDump,
			Value: &FbsRTC.ConsumerDumpRequestT{},
		},
	})
	if err != nil {
		return nil, err
	}
	resp := msg.(*FbsRTC.ConsumerDumpT)
	return &ConsumerDump{
		Id:                         resp.Id,
		ProducerId:                 resp.ProducerId,
		Type:                       ConsumerType(strings.ToLower(resp.Type.String())),
		Kind:                       MediaKind(strings.ToLower(resp.Kind.String())),
		RtpParameters:              parseRtpParameters(resp.RtpParameters),
		ConsumableRtpEncodings:     collect(resp.ConsumableRtpEncodings, parseRtpEncodingParameters),
		SupportedCodecPayloadTypes: collect(resp.SupportedCodecPayloadTypes, func(v byte) int { return int(v) }),
		TraceEventTypes: collect(resp.TraceEventTypes, func(v FbsConsumerTypes.TraceEventType) ConsumerTraceEventType {
			return ConsumerTraceEventType(strings.ToLower(v.String()))
		}),
		Paused:                 resp.Paused,
		ProducerPaused:         resp.ProducerPaused,
		Priority:               resp.Priority,
		RtpStreams:             collect(resp.RtpStreams, parseRtpStreamDump),
		PreferredSpatialLayer:  resp.PreferredSpatialLayer,
		TargetSpatialLayer:     resp.TargetSpatialLayer,
		CurrentSpatialLayer:    resp.CurrentSpatialLayer,
		PreferredTemporalLayer: resp.PreferredTemporalLayer,
		TargetTemporalLayer:    resp.TargetTemporalLayer,
		CurrentTemporalLayer:   resp.CurrentTemporalLayer,
	}, nil
}

// GetStats returns Consumer stats.
func (c *Consumer) GetStats() ([]Stats, error) {
	return c.GetStatsContext(context.Background())
}

func (c *Consumer) GetStatsContext(ctx context.Context) ([]Stats, error) {
	c.logger.DebugContext(ctx, "GetStats()")

	msg, err := c.channel.Request(ctx, &FbsChannel.ChannelRequestT{
		Body: &FbsChannel.ChannelRequestBodyT{
			Type:  FbsChannel.ChannelRequestBodyConsumerGetStats,
			Value: &FbsRTC.ConsumerGetStatsRequestT{},
		},
		HandlerId: c.Id(),
	})
	if err != nil {
		return nil, err
	}
	return parseStats(msg.(*FbsRTC.StatsCollectorGetStatsResponseT)), nil
}

// Pause the Consumer.
func (c *Consumer) Pause() error {
	return c.PauseContext(context.Background())
}

func (c *Consumer) PauseContext(ctx context.Context) error {
	c.logger.DebugContext(ctx, "Pause()")

	c.mu.Lock()

	_, err := c.channel.Request(ctx, &FbsChannel.ChannelRequestT{
		Body: &FbsChannel.ChannelRequestBodyT{
			Type:  FbsChannel.ChannelRequestBodyConsumerPause,
			Value: &FbsRTC.ConsumerPauseRequestT{},
		},
		HandlerId: c.Id(),
	})
	if err != nil {
		c.mu.Unlock()
		return err
	}
	wasPaused := c.data.Paused
	listeners := c.pauseListeners.list()
	c.data.Paused = true
	c.mu.Unlock()

	if !wasPaused {
		for _, listener := range listeners {
			listener(ctx)
		}
	}

	return err
}

// Resume the Consumer.
func (c *Consumer) Resume() error {
	return c.ResumeContext(context.Background())
}

func (c *Consumer) ResumeContext(ctx context.Context) error {
	c.logger.DebugContext(ctx, "Resume()")

	c.mu.Lock()

	_, err := c.channel.Request(ctx, &FbsChannel.ChannelRequestT{
		Body: &FbsChannel.ChannelRequestBodyT{
			Type:  FbsChannel.ChannelRequestBodyConsumerResume,
			Value: &FbsRTC.ConsumerResumeRequestT{},
		},
		HandlerId: c.Id(),
	})
	if err != nil {
		c.mu.Unlock()
		return err
	}

	wasPaused := c.data.Paused
	listeners := c.resumeListeners.list()
	c.data.Paused = false

	c.mu.Unlock()

	if wasPaused {
		for _, listener := range listeners {
			listener(ctx)
		}
	}

	return err
}

// SetPreferredLayers set preferred video layers.
func (c *Consumer) SetPreferredLayers(layers ConsumerLayers) error {
	return c.SetPreferredLayersContext(context.Background(), layers)
}

func (c *Consumer) SetPreferredLayersContext(ctx context.Context, layers ConsumerLayers) error {
	c.logger.DebugContext(ctx, "SetPreferredLayers()")

	c.mu.Lock()
	defer c.mu.Unlock()

	msg, err := c.channel.Request(ctx, &FbsChannel.ChannelRequestT{
		HandlerId: c.Id(),
		Body: &FbsChannel.ChannelRequestBodyT{
			Type: FbsChannel.ChannelRequestBodyConsumerSetPreferredLayers,
			Value: &FbsRTC.ConsumerSetPreferredLayersRequestT{
				PreferredLayers: &FbsRTC.ConsumerLayersT{
					SpatialLayer:  layers.SpatialLayer,
					TemporalLayer: layers.TemporalLayer,
				},
			},
		},
	})
	if err != nil {
		return err
	}
	result := msg.(*FbsRTC.ConsumerSetPreferredLayersResponseT)
	if result.PreferredLayers != nil {
		c.data.PreferredLayers = &ConsumerLayers{
			SpatialLayer:  result.PreferredLayers.SpatialLayer,
			TemporalLayer: result.PreferredLayers.TemporalLayer,
		}
	}
	return nil
}

// SetPriority set priority.
func (c *Consumer) SetPriority(priority byte) error {
	return c.SetPriorityContext(context.Background(), priority)
}

func (c *Consumer) SetPriorityContext(ctx context.Context, priority byte) error {
	c.logger.DebugContext(ctx, "SetPriority()")

	c.mu.Lock()
	defer c.mu.Unlock()

	_, err := c.channel.Request(ctx, &FbsChannel.ChannelRequestT{
		HandlerId: c.Id(),
		Body: &FbsChannel.ChannelRequestBodyT{
			Type: FbsChannel.ChannelRequestBodyConsumerSetPriority,
			Value: &FbsRTC.ConsumerSetPriorityRequestT{
				Priority: priority,
			},
		},
	})
	if err != nil {
		return err
	}
	c.priority = priority
	return nil
}

// UnsetPriority unset priority.
func (c *Consumer) UnsetPriority() error {
	return c.UnsetPriorityContext(context.Background())
}

func (c *Consumer) UnsetPriorityContext(ctx context.Context) error {
	return c.SetPriorityContext(ctx, 1)
}

// RequestKeyFrame request a key frame to the Producer.
func (c *Consumer) RequestKeyFrame() error {
	return c.RequestKeyFrameContext(context.Background())
}

func (c *Consumer) RequestKeyFrameContext(ctx context.Context) error {
	c.logger.DebugContext(ctx, "RequestKeyFrame()")

	_, err := c.channel.Request(ctx, &FbsChannel.ChannelRequestT{
		Body: &FbsChannel.ChannelRequestBodyT{
			Type:  FbsChannel.ChannelRequestBodyConsumerRequestKeyFrame,
			Value: &FbsRTC.ConsumerRequestKeyFrameRequestT{},
		},
		HandlerId: c.Id(),
	})
	return err
}

// EnableTraceEvent enable "trace" event.
func (c *Consumer) EnableTraceEvent(events []ConsumerTraceEventType) error {
	return c.EnableTraceEventContext(context.Background(), events)
}

func (c *Consumer) EnableTraceEventContext(ctx context.Context, events []ConsumerTraceEventType) error {
	c.logger.DebugContext(ctx, "EnableTraceEvent()")

	events = filter(events, func(typ ConsumerTraceEventType) bool {
		_, ok := FbsConsumerTypes.EnumValuesTraceEventType[strings.ToUpper(string(typ))]
		return ok
	})

	_, err := c.channel.Request(ctx, &FbsChannel.ChannelRequestT{
		HandlerId: c.Id(),
		Body: &FbsChannel.ChannelRequestBodyT{
			Type: FbsChannel.ChannelRequestBodyConsumerEnableTraceEvent,
			Value: &FbsRTC.ConsumerEnableTraceEventRequestT{
				Events: collect(events, func(event ConsumerTraceEventType) FbsConsumerTypes.TraceEventType {
					return FbsConsumerTypes.EnumValuesTraceEventType[strings.ToUpper(string(event))]
				}),
			},
		},
	})

	return err
}

// OnPause adds a listener on the "pause" event. Call the returned function to
// remove the listener again.
func (c *Consumer) OnPause(listener func(ctx context.Context)) (removeListener func()) {
	return addListener(&c.mu, &c.pauseListeners, listener)
}

// OnResume adds a listener on the "resume" event. Call the returned function to
// remove the listener again.
func (c *Consumer) OnResume(listener func(ctx context.Context)) (removeListener func()) {
	return addListener(&c.mu, &c.resumeListeners, listener)
}

// OnProducerClose adds a listener on the "producerclose" event. Call the
// returned function to remove the listener again.
func (c *Consumer) OnProducerClose(listener func(ctx context.Context)) (removeListener func()) {
	return addListener(&c.mu, &c.producerCloseListeners, listener)
}

// OnProducerPause adds a listener on the "producerpause" event. Call the
// returned function to remove the listener again.
func (c *Consumer) OnProducerPause(listener func(ctx context.Context)) (removeListener func()) {
	return addListener(&c.mu, &c.producerPauseListeners, listener)
}

// OnProducerResume adds a listener on the "producerresume" event. Call the
// returned function to remove the listener again.
func (c *Consumer) OnProducerResume(listener func(ctx context.Context)) (removeListener func()) {
	return addListener(&c.mu, &c.producerResumeListeners, listener)
}

// OnTransportClosed adds a listener on the "transportclosed" event. Call the
// returned function to remove the listener again.
func (c *Consumer) OnTransportClosed(listener func(ctx context.Context)) (removeListener func()) {
	return addListener(&c.mu, &c.transportCloseListeners, listener)
}

// OnScore adds a listener on the "score" event. Call the returned function to
// remove the listener again.
func (c *Consumer) OnScore(listener func(score ConsumerScore)) (removeListener func()) {
	return addListener(&c.mu, &c.scoreListeners, listener)
}

// OnLayersChange adds a listener on the "layerschange" event. Call the returned
// function to remove the listener again.
func (c *Consumer) OnLayersChange(listener func(layers *ConsumerLayers)) (removeListener func()) {
	return addListener(&c.mu, &c.layersChangeListeners, listener)
}

// OnTrace adds a listener on the "trace" event. Call the returned function to
// remove the listener again.
func (c *Consumer) OnTrace(listener func(trace ConsumerTraceEventData)) (removeListener func()) {
	return addListener(&c.mu, &c.traceListeners, listener)
}

// OnRtp adds a listener on the "rtp" event. Call the returned function to remove
// the listener again.
func (c *Consumer) OnRtp(listener func(data []byte)) (removeListener func()) {
	return addListener(&c.mu, &c.rtpListeners, listener)
}

func (c *Consumer) handleWorkerNotifications() {
	c.sub = c.channel.Subscribe(c.Id(), func(ctx context.Context, notification *FbsChannel.ChannelNotificationT) {
		switch event, body := notification.Body.Type, notification.Body; event {
		case FbsChannel.ChannelNotificationBodyConsumerProducerClose:
			c.mu.Lock()
			if c.closed {
				c.mu.Unlock()
				return
			}
			c.closed = true
			listeners := c.producerCloseListeners.list()
			c.mu.Unlock()

			ctx = channel.UnwrapContext(ctx, c.ProducerId())

			for _, listener := range listeners {
				listener(ctx)
			}
			c.cleanupAfterClosed(ctx)

		case FbsChannel.ChannelNotificationBodyConsumerProducerPause:
			c.mu.Lock()
			if c.data.ProducerPaused {
				c.mu.Unlock()
				break
			}
			c.data.ProducerPaused = true
			paused := c.data.Paused
			pauseListeners := c.pauseListeners.list()
			producerPauseListeners := c.producerPauseListeners.list()
			c.mu.Unlock()

			ctx = channel.UnwrapContext(ctx, c.ProducerId())

			for _, listener := range producerPauseListeners {
				listener(ctx)
			}
			if !paused {
				for _, listener := range pauseListeners {
					listener(ctx)
				}
			}

		case FbsChannel.ChannelNotificationBodyConsumerProducerResume:
			c.mu.Lock()
			if !c.data.ProducerPaused {
				c.mu.Unlock()
				break
			}
			c.data.ProducerPaused = false
			paused := c.data.Paused
			resumeListeners := c.resumeListeners.list()
			producerResumeListeners := c.producerResumeListeners.list()
			c.mu.Unlock()

			ctx = channel.UnwrapContext(ctx, c.ProducerId())

			for _, listener := range producerResumeListeners {
				listener(ctx)
			}
			if !paused {
				for _, listener := range resumeListeners {
					listener(ctx)
				}
			}

		case FbsChannel.ChannelNotificationBodyConsumerScore:
			notification := body.Value.(*FbsRTC.ConsumerScoreNotificationT)
			score := ConsumerScore{
				Score:         int(notification.Score.Score),
				ProducerScore: int(notification.Score.ProducerScore),
				ProducerScores: ifElse(notification.Score.ProducerScores != nil, func() []int {
					return collect(notification.Score.ProducerScores, func(v byte) int {
						return int(v)
					})
				}),
			}

			c.mu.Lock()
			c.data.Score = score
			listeners := c.scoreListeners.list()
			c.mu.Unlock()

			for _, listener := range listeners {
				listener(score)
			}

		case FbsChannel.ChannelNotificationBodyConsumerLayersChange:
			notification := body.Value.(*FbsRTC.ConsumerLayersChangeNotificationT)
			var layers *ConsumerLayers
			if notification.Layers != nil {
				layers = &ConsumerLayers{
					SpatialLayer:  notification.Layers.SpatialLayer,
					TemporalLayer: notification.Layers.TemporalLayer,
				}
			}
			c.mu.Lock()
			c.currentLayers = layers
			listeners := c.layersChangeListeners.list()
			c.mu.Unlock()

			for _, listener := range listeners {
				listener(layers)
			}

		case FbsChannel.ChannelNotificationBodyConsumerTrace:
			notification := body.Value.(*FbsRTC.ConsumerTraceNotificationT)
			trace := ConsumerTraceEventData{
				Type:      ConsumerTraceEventType(strings.ToLower(notification.Type.String())),
				Timestamp: notification.Timestamp,
				Direction: orElse(notification.Direction == FbsConsumerTypes.TraceDirectionDIRECTION_IN, "in", "out"),
				Info:      parseConsumerTraceInfo(notification.Info),
			}
			c.mu.RLock()
			listeners := c.traceListeners.list()
			c.mu.RUnlock()

			for _, listener := range listeners {
				listener(trace)
			}

		case FbsChannel.ChannelNotificationBodyConsumerRtp:
			notification := body.Value.(*FbsRTC.ConsumerRtpNotificationT)
			data := notification.Data
			c.mu.RLock()
			listeners := c.rtpListeners.list()
			c.mu.RUnlock()

			for _, listener := range listeners {
				listener(data)
			}

		default:
			c.logger.Warn("ignoring unknown event in channel listener", "event", event)
		}
	})
}

func (c *Consumer) transportClosed(ctx context.Context) {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	listeners := c.transportCloseListeners.list()
	c.mu.Unlock()
	c.logger.DebugContext(ctx, "transportClosed()")

	for _, listener := range listeners {
		listener(ctx)
	}

	c.cleanupAfterClosed(ctx)
}

func (c *Consumer) cleanupAfterClosed(ctx context.Context) {
	c.sub.Unsubscribe()
	c.notifyClosed(ctx)
}

func (c *Consumer) syncProducer(producer *Producer) {
	c.mu.Lock()
	c.data.ProducerPaused = producer.Paused()
	c.mu.Unlock()
}

func parseRtpStreamDump(stream *FbsRTP.RtpStreamDumpT) *RtpStreamDump {
	return &RtpStreamDump{
		Params: RtpStreamParametersDump{
			EncodingIdx:    stream.Params.EncodingIdx,
			Ssrc:           stream.Params.Ssrc,
			PayloadType:    stream.Params.PayloadType,
			MimeType:       stream.Params.MimeType,
			ClockRate:      stream.Params.ClockRate,
			Rid:            stream.Params.Rid,
			Cname:          stream.Params.Cname,
			RtxSsrc:        stream.Params.RtxSsrc,
			RtxPayloadType: stream.Params.RtxPayloadType,
			UseNack:        stream.Params.UseNack,
			UsePli:         stream.Params.UsePli,
			UseFir:         stream.Params.UseFir,
			UseInBandFec:   stream.Params.UseInBandFec,
			UseDtx:         stream.Params.UseDtx,
			SpatialLayers:  stream.Params.SpatialLayers,
			TemporalLayers: stream.Params.TemporalLayers,
		},
		Score: stream.Score,
	}
}

func parseConsumerTraceInfo(info *FbsRTC.ConsumerTraceInfoT) any {
	switch info.Type {
	case FbsRTC.ConsumerTraceInfoConsumerRtpTraceInfo:
		value := info.Value.(*FbsRTC.ConsumerRtpTraceInfoT)
		return &RtpTraceInfo{
			RtpPacket: ref(RtpPacketDump(*value.RtpPacket)),
			IsRtx:     value.IsRtx,
		}

	case FbsRTC.ConsumerTraceInfoConsumerKeyFrameTraceInfo:
		value := info.Value.(*FbsRTC.ConsumerKeyFrameTraceInfoT)
		return &KeyFrameTraceInfo{
			RtpPacket: ref(RtpPacketDump(*value.RtpPacket)),
			IsRtx:     value.IsRtx,
		}

	case FbsRTC.ConsumerTraceInfoConsumerFirTraceInfo:
		value := info.Value.(*FbsRTC.ConsumerFirTraceInfoT)
		return &FirTraceInfo{
			Ssrc: value.Ssrc,
		}

	case FbsRTC.ConsumerTraceInfoConsumerPliTraceInfo:
		value := info.Value.(*FbsRTC.ConsumerPliTraceInfoT)
		return &PliTraceInfo{
			Ssrc: value.Ssrc,
		}

	default:
		return nil
	}

}
