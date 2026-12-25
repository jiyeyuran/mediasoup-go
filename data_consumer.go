package mediasoup

import (
	"context"
	"log/slog"
	"slices"
	"unsafe"

	FbsChannel "github.com/jiyeyuran/mediasoup-go/v2/internal/FBS/Channel"
	FbsRTC "github.com/jiyeyuran/mediasoup-go/v2/internal/FBS/RTC"
	FbsDataConsumerTypes "github.com/jiyeyuran/mediasoup-go/v2/internal/FBS/RTC/DataConsumerTypes"
	"github.com/jiyeyuran/mediasoup-go/v2/internal/channel"
)

var (
	emptyBytes  = [1]byte{0}
	emptyString = [1]byte{' '}
)

type dataconsumerData struct {
	TransportId          string
	DataConsumerId       string
	DataProducerId       string
	Type                 DataConsumerType
	SctpStreamParameters *SctpStreamParameters
	Label                string
	Protocol             string
	AppData              H

	// changable fields
	Paused             bool
	DataProducerPaused bool
	Subchannels        []uint16
}

type DataConsumer struct {
	baseListener

	channel                     *channel.Channel
	data                        *dataconsumerData
	closed                      bool
	pauseListeners              listenerList[func(context.Context)]
	resumeListeners             listenerList[func(context.Context)]
	transportCloseListeners     listenerList[func(context.Context)]
	dataProducerCloseListeners  listenerList[func(context.Context)]
	dataProducerPauseListeners  listenerList[func(context.Context)]
	dataProducerResumeListeners listenerList[func(context.Context)]
	sctpSendBufferFullListeners listenerList[func()]
	bufferedAmountLowListeners  listenerList[func(bufferAmount uint32)]
	messageListeners            listenerList[func(payload []byte, ppid SctpPayloadType)]
	sub                         *channel.Subscription
	logger                      *slog.Logger
}

func newDataConsumer(channel *channel.Channel, logger *slog.Logger, data *dataconsumerData) *DataConsumer {
	c := &DataConsumer{
		channel: channel,
		data:    data,
		logger:  logger.With("dataConsumerId", data.DataConsumerId),
	}
	c.sub = c.handleWorkerNotifications()
	return c
}

// Id returns DataConsumer id.
func (c *DataConsumer) Id() string {
	return c.data.DataConsumerId
}

// DataProducerId returns the associated DataProducer id.
func (c *DataConsumer) DataProducerId() string {
	return c.data.DataProducerId
}

// Type returns DataConsumer type.
func (c *DataConsumer) Type() DataConsumerType {
	return c.data.Type
}

// SctpStreamParameters returns SCTP stream parameters.
func (c *DataConsumer) SctpStreamParameters() *SctpStreamParameters {
	return c.data.SctpStreamParameters
}

// Label returns DataChannel label.
func (c *DataConsumer) Label() string {
	return c.data.Label
}

// Protocol returns DataChannel protocol.
func (c *DataConsumer) Protocol() string {
	return c.data.Protocol
}

// Paused returns whether the DataConsumer is paused.
func (c *DataConsumer) Paused() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return c.data.Paused
}

// DataProducerPaused returns whether the associated DataProducer is paused.
func (c *DataConsumer) DataProducerPaused() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return c.data.DataProducerPaused
}

// Subchannels returns the current subchannels this DataConsumer is subscribed to.
func (c *DataConsumer) Subchannels() []uint16 {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return slices.Clone(c.data.Subchannels)
}

// AppData returns app custom data.
func (c *DataConsumer) AppData() H {
	return c.data.AppData
}

// Closed returns whether the DataConsumer is closed.
func (c *DataConsumer) Closed() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return c.closed
}

// Close the DataConsumer.
func (c *DataConsumer) Close() error {
	return c.CloseContext(context.Background())
}

func (c *DataConsumer) CloseContext(ctx context.Context) error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil
	}
	c.logger.DebugContext(ctx, "Close()")

	_, err := c.channel.Request(ctx, &FbsChannel.ChannelRequestT{
		HandlerId: c.data.TransportId,
		Body: &FbsChannel.ChannelRequestBodyT{
			Type: FbsChannel.ChannelRequestBodyTransportCloseDataConsumer,
			Value: &FbsRTC.TransportCloseDataConsumerRequestT{
				DataConsumerId: c.Id(),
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

// Dump DataConsumer.
func (c *DataConsumer) Dump() (*DataConsumerDump, error) {
	return c.DumpContext(context.Background())
}

func (c *DataConsumer) DumpContext(ctx context.Context) (*DataConsumerDump, error) {
	c.logger.DebugContext(ctx, "Dump()")

	msg, err := c.channel.Request(ctx, &FbsChannel.ChannelRequestT{
		HandlerId: c.Id(),
		Body: &FbsChannel.ChannelRequestBodyT{
			Type:  FbsChannel.ChannelRequestBodyDataConsumerDump,
			Value: &FbsRTC.DataConsumerDumpRequestT{},
		},
	})
	if err != nil {
		return nil, err
	}
	resp := msg.(*FbsRTC.DataConsumerDumpT)
	dump := &DataConsumerDump{
		Id:                         resp.Id,
		Subchannels:                resp.Subchannels,
		Paused:                     resp.Paused,
		DataProducerId:             resp.DataProducerId,
		Type:                       orElse(resp.Type == FbsDataConsumerTypes.TypeDIRECT, DataConsumerDirect, DataConsumerSctp),
		BufferedAmount:             resp.BufferedAmount,
		Label:                      resp.Label,
		Protocol:                   resp.Protocol,
		BufferedAmountLowThreshold: resp.BufferedAmountLowThreshold,
	}

	if resp.SctpStreamParameters != nil {
		dump.SctpStreamParameters = &SctpStreamParameters{
			StreamId:          resp.SctpStreamParameters.StreamId,
			Ordered:           resp.SctpStreamParameters.Ordered,
			MaxPacketLifeTime: resp.SctpStreamParameters.MaxPacketLifeTime,
			MaxRetransmits:    resp.SctpStreamParameters.MaxRetransmits,
		}
	}

	return dump, nil
}

// GetStats returns DataConsumer stats.
func (c *DataConsumer) GetStats() ([]Stats, error) {
	return c.GetStatsContext(context.Background())
}

func (c *DataConsumer) GetStatsContext(ctx context.Context) ([]Stats, error) {
	c.logger.DebugContext(ctx, "GetStats()")

	msg, err := c.channel.Request(ctx, &FbsChannel.ChannelRequestT{
		Body: &FbsChannel.ChannelRequestBodyT{
			Type:  FbsChannel.ChannelRequestBodyDataConsumerGetStats,
			Value: &FbsRTC.DataConsumerGetStatsRequestT{},
		},
		HandlerId: c.Id(),
	})
	if err != nil {
		return nil, err
	}
	return parseStats(msg.(*FbsRTC.StatsCollectorGetStatsResponseT)), nil
}

// Pause the DataConsumer.
func (c *DataConsumer) Pause() error {
	return c.PauseContext(context.Background())
}

func (c *DataConsumer) PauseContext(ctx context.Context) error {
	c.logger.DebugContext(ctx, "Pause()")

	c.mu.Lock()

	_, err := c.channel.Request(ctx, &FbsChannel.ChannelRequestT{
		Body: &FbsChannel.ChannelRequestBodyT{
			Type:  FbsChannel.ChannelRequestBodyDataConsumerPause,
			Value: &FbsRTC.DataConsumerPauseRequestT{},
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

	if !wasPaused && !c.data.DataProducerPaused {
		for _, listener := range listeners {
			listener(ctx)
		}
	}

	return err
}

// Resume the DataConsumer.
func (c *DataConsumer) Resume() error {
	return c.ResumeContext(context.Background())
}

func (c *DataConsumer) ResumeContext(ctx context.Context) error {
	c.logger.DebugContext(ctx, "Resume()")

	c.mu.Lock()

	_, err := c.channel.Request(ctx, &FbsChannel.ChannelRequestT{
		Body: &FbsChannel.ChannelRequestBodyT{
			Type:  FbsChannel.ChannelRequestBodyDataConsumerResume,
			Value: &FbsRTC.DataConsumerResumeRequestT{},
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

	if wasPaused && !c.data.DataProducerPaused {
		for _, listener := range listeners {
			listener(ctx)
		}
	}

	return err
}

// SetBufferedAmountLowThreshold set buffered amount low threshold.
func (c *DataConsumer) SetBufferedAmountLowThreshold(threshold uint32) error {
	return c.SetBufferedAmountLowThresholdContext(context.Background(), threshold)
}

func (c *DataConsumer) SetBufferedAmountLowThresholdContext(ctx context.Context, threshold uint32) error {
	c.logger.DebugContext(ctx, "SetBufferedAmountLowThreshold()")

	_, err := c.channel.Request(ctx, &FbsChannel.ChannelRequestT{
		HandlerId: c.Id(),
		Body: &FbsChannel.ChannelRequestBodyT{
			Type: FbsChannel.ChannelRequestBodyDataConsumerSetBufferedAmountLowThreshold,
			Value: &FbsRTC.DataConsumerSetBufferedAmountLowThresholdRequestT{
				Threshold: threshold,
			},
		},
	})
	return err
}

// GetBufferedAmount returns buffered amount size.
func (c *DataConsumer) GetBufferedAmount() (uint32, error) {
	return c.GetBufferedAmountContext(context.Background())
}

func (c *DataConsumer) GetBufferedAmountContext(ctx context.Context) (uint32, error) {
	c.logger.DebugContext(ctx, "GetBufferedAmount()")

	msg, err := c.channel.Request(ctx, &FbsChannel.ChannelRequestT{
		Body: &FbsChannel.ChannelRequestBodyT{
			Type:  FbsChannel.ChannelRequestBodyDataConsumerGetBufferedAmount,
			Value: &FbsRTC.DataConsumerGetBufferedAmountRequestT{},
		},
		HandlerId: c.Id(),
	})
	if err != nil {
		return 0, err
	}
	resp := msg.(*FbsRTC.DataConsumerGetBufferedAmountResponseT)
	return resp.BufferedAmount, nil
}

// Send data and returns the current buffered amount of the DataConsumer.
func (c *DataConsumer) Send(data []byte, options ...DataConsumerSendOption) (bufferedAmount uint32, err error) {
	return c.SendContext(context.Background(), data, options...)
}

func (c *DataConsumer) SendContext(ctx context.Context, data []byte, options ...DataConsumerSendOption) (bufferedAmount uint32, err error) {
	c.logger.DebugContext(ctx, "Send()")

	var payloadType SctpPayloadType

	/**
	 * +-------------------------------+----------+
	 * | Value                         | SCTP     |
	 * |                               | PPID     |
	 * +-------------------------------+----------+
	 * | WebRTC String                 | 51       |
	 * | WebRTC Binary Partial         | 52       |
	 * | (Deprecated)                  |          |
	 * | WebRTC Binary                 | 53       |
	 * | WebRTC String Partial         | 54       |
	 * | (Deprecated)                  |          |
	 * | WebRTC String Empty           | 56       |
	 * | WebRTC Binary Empty           | 57       |
	 * +-------------------------------+----------+
	 */
	if len(data) == 0 {
		data, payloadType = emptyBytes[:], SctpPayloadWebRTCBinaryEmpty
	} else {
		payloadType = SctpPayloadWebRTCBinary
	}

	opts := &DataConsumerSendOptions{
		PPID: payloadType,
	}

	for _, option := range options {
		option(opts)
	}

	return c.send(ctx, data, opts.PPID)
}

// SendText send text and returns the current buffered amount of the DataConsumer.
func (c *DataConsumer) SendText(message string) (bufferedAmount uint32, err error) {
	return c.SendTextContext(context.Background(), message)
}

func (c *DataConsumer) SendTextContext(ctx context.Context, message string) (bufferedAmount uint32, err error) {
	c.logger.DebugContext(ctx, "SendText()")

	ppid := SctpPayloadWebRTCString
	data := unsafe.Slice(unsafe.StringData(message), len(message))

	if len(data) == 0 {
		data, ppid = emptyString[:], SctpPayloadWebRTCStringEmpty
	}

	return c.send(ctx, data, ppid)
}

func (c *DataConsumer) send(ctx context.Context, data []byte, ppid SctpPayloadType) (uint32, error) {
	msg, err := c.channel.Request(ctx, &FbsChannel.ChannelRequestT{
		HandlerId: c.Id(),
		Body: &FbsChannel.ChannelRequestBodyT{
			Type: FbsChannel.ChannelRequestBodyDataConsumerSend,
			Value: &FbsRTC.DataConsumerSendRequestT{
				Data: data,
				Ppid: uint32(ppid),
			},
		},
	})
	if err != nil {
		return 0, err
	}
	resp, _ := msg.(*FbsRTC.DataConsumerSendResponseT)
	if resp == nil {
		return 0, nil
	}
	return resp.BufferedAmount, nil
}

func (c *DataConsumer) SetSubchannels(subchannels []uint16) error {
	return c.SetSubchannelsContext(context.Background(), subchannels)
}

func (c *DataConsumer) SetSubchannelsContext(ctx context.Context, subchannels []uint16) error {
	c.logger.DebugContext(ctx, "SetSubchannels()")

	c.mu.Lock()
	defer c.mu.Unlock()

	msg, err := c.channel.Request(ctx, &FbsChannel.ChannelRequestT{
		HandlerId: c.Id(),
		Body: &FbsChannel.ChannelRequestBodyT{
			Type: FbsChannel.ChannelRequestBodyDataConsumerSetSubchannels,
			Value: &FbsRTC.DataConsumerSetSubchannelsRequestT{
				Subchannels: subchannels,
			},
		},
	})
	if err != nil {
		return err
	}
	resp := msg.(*FbsRTC.DataConsumerSetSubchannelsResponseT)
	c.data.Subchannels = resp.Subchannels
	return nil
}

func (c *DataConsumer) AddSubChannel(subchannel uint16) error {
	return c.AddSubChannelContext(context.Background(), subchannel)
}

func (c *DataConsumer) AddSubChannelContext(ctx context.Context, subchannel uint16) error {
	c.logger.DebugContext(ctx, "AddSubChannel()")

	c.mu.Lock()
	defer c.mu.Unlock()

	msg, err := c.channel.Request(ctx, &FbsChannel.ChannelRequestT{
		HandlerId: c.Id(),
		Body: &FbsChannel.ChannelRequestBodyT{
			Type: FbsChannel.ChannelRequestBodyDataConsumerAddSubchannel,
			Value: &FbsRTC.DataConsumerAddSubchannelRequestT{
				Subchannel: subchannel,
			},
		},
	})
	if err != nil {
		return err
	}
	resp := msg.(*FbsRTC.DataConsumerAddSubchannelResponseT)
	c.data.Subchannels = resp.Subchannels
	return nil
}

func (c *DataConsumer) RemoveSubChannel(subchannel uint16) error {
	return c.RemoveSubChannelContext(context.Background(), subchannel)
}

func (c *DataConsumer) RemoveSubChannelContext(ctx context.Context, subchannel uint16) error {
	c.logger.DebugContext(ctx, "RemoveSubChannel()")

	c.mu.Lock()
	defer c.mu.Unlock()

	msg, err := c.channel.Request(ctx, &FbsChannel.ChannelRequestT{
		HandlerId: c.Id(),
		Body: &FbsChannel.ChannelRequestBodyT{
			Type: FbsChannel.ChannelRequestBodyDataConsumerRemoveSubchannel,
			Value: &FbsRTC.DataConsumerRemoveSubchannelRequestT{
				Subchannel: subchannel,
			},
		},
	})
	if err != nil {
		return err
	}
	resp := msg.(*FbsRTC.DataConsumerRemoveSubchannelResponseT)
	c.data.Subchannels = resp.Subchannels
	return nil
}

// OnPause adds a listener on the "pause" event. Call the returned function to
// remove the listener again.
func (c *DataConsumer) OnPause(listener func(ctx context.Context)) (removeListener func()) {
	return addListener(&c.mu, &c.pauseListeners, listener)
}

// OnResume adds a listener on the "resume" event. Call the returned function to
// remove the listener again.
func (c *DataConsumer) OnResume(listener func(ctx context.Context)) (removeListener func()) {
	return addListener(&c.mu, &c.resumeListeners, listener)
}

// OnTransportClosed adds a listener on the "transportclosed" event. Call the
// returned function to remove the listener again.
func (c *DataConsumer) OnTransportClosed(listener func(ctx context.Context)) (removeListener func()) {
	return addListener(&c.mu, &c.transportCloseListeners, listener)
}

// OnDataProducerClose adds a listener on the "dataproducerclose" event. Call the
// returned function to remove the listener again.
func (c *DataConsumer) OnDataProducerClose(listener func(ctx context.Context)) (removeListener func()) {
	return addListener(&c.mu, &c.dataProducerCloseListeners, listener)
}

// OnDataProducerPause adds a listener on the "dataproducerpause" event. Call the
// returned function to remove the listener again.
func (c *DataConsumer) OnDataProducerPause(listener func(ctx context.Context)) (removeListener func()) {
	return addListener(&c.mu, &c.dataProducerPauseListeners, listener)
}

// OnDataProducerResume adds a listener on the "dataproducerresume" event. Call
// the returned function to remove the listener again.
func (c *DataConsumer) OnDataProducerResume(listener func(ctx context.Context)) (removeListener func()) {
	return addListener(&c.mu, &c.dataProducerResumeListeners, listener)
}

// OnSctpSendBufferFull adds a listener on the "sctpsendbufferfull" event. Call
// the returned function to remove the listener again.
func (c *DataConsumer) OnSctpSendBufferFull(listener func()) (removeListener func()) {
	return addListener(&c.mu, &c.sctpSendBufferFullListeners, listener)
}

// OnBufferedAmountLow adds a listener on the "bufferedamountlow" event. Call the
// returned function to remove the listener again.
func (c *DataConsumer) OnBufferedAmountLow(listener func(bufferAmount uint32)) (removeListener func()) {
	return addListener(&c.mu, &c.bufferedAmountLowListeners, listener)
}

// OnMessage adds a listener on the "message" event. Call the returned function to
// remove the listener again.
func (c *DataConsumer) OnMessage(listener func(payload []byte, ppid SctpPayloadType)) (removeListener func()) {
	return addListener(&c.mu, &c.messageListeners, listener)
}

func (c *DataConsumer) handleWorkerNotifications() *channel.Subscription {
	return c.channel.Subscribe(c.Id(), func(ctx context.Context, notification *FbsChannel.ChannelNotificationT) {
		switch event, body := notification.Body.Type, notification.Body; event {
		case FbsChannel.ChannelNotificationBodyDataConsumerDataProducerClose:
			c.mu.RLock()
			dataProducerCloseListeners := c.dataProducerCloseListeners.list()
			c.mu.RUnlock()

			ctx = channel.UnwrapContext(ctx, c.DataProducerId())
			for _, listener := range dataProducerCloseListeners {
				listener(ctx)
			}
			c.dataProducerClosed(ctx)

		case FbsChannel.ChannelNotificationBodyDataConsumerDataProducerPause:
			c.mu.Lock()
			if c.data.DataProducerPaused {
				c.mu.Unlock()
				return
			}
			c.data.DataProducerPaused = true
			paused := c.data.Paused
			listeners := c.pauseListeners.list()
			dataProducerPauseListeners := c.dataProducerPauseListeners.list()
			c.mu.Unlock()

			ctx = channel.UnwrapContext(ctx, c.DataProducerId())

			for _, listener := range dataProducerPauseListeners {
				listener(ctx)
			}
			if !paused {
				for _, listener := range listeners {
					listener(ctx)
				}
			}

		case FbsChannel.ChannelNotificationBodyDataConsumerDataProducerResume:
			c.mu.Lock()
			if !c.data.DataProducerPaused {
				c.mu.Unlock()
				return
			}
			c.data.DataProducerPaused = false
			paused := c.data.Paused
			listeners := c.resumeListeners.list()
			dataProducerResumeListeners := c.dataProducerResumeListeners.list()
			c.mu.Unlock()

			ctx = channel.UnwrapContext(ctx, c.DataProducerId())

			for _, listener := range dataProducerResumeListeners {
				listener(ctx)
			}
			if paused {
				for _, listener := range listeners {
					listener(ctx)
				}
			}

		case FbsChannel.ChannelNotificationBodyDataConsumerSctpSendBufferFull:
			c.mu.RLock()
			listeners := c.sctpSendBufferFullListeners.list()
			c.mu.RUnlock()

			for _, listener := range listeners {
				listener()
			}

		case FbsChannel.ChannelNotificationBodyDataConsumerBufferedAmountLow:
			Notification := body.Value.(*FbsRTC.DataConsumerBufferedAmountLowNotificationT)
			c.mu.RLock()
			listeners := c.bufferedAmountLowListeners.list()
			c.mu.RUnlock()

			for _, listener := range listeners {
				listener(Notification.BufferedAmount)
			}

		case FbsChannel.ChannelNotificationBodyDataConsumerMessage:
			notification := body.Value.(*FbsRTC.DataConsumerMessageNotificationT)
			c.mu.RLock()
			listeners := c.messageListeners.list()
			c.mu.RUnlock()

			for _, listener := range listeners {
				listener(notification.Data, SctpPayloadType(notification.Ppid))
			}

		default:
			c.logger.Warn("ignoring unknown event", "event", event.String())
		}
	})
}

func (c *DataConsumer) dataProducerClosed(ctx context.Context) {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	c.mu.Unlock()

	c.cleanupAfterClosed(ctx)
}

func (c *DataConsumer) transportClosed(ctx context.Context) {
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

func (c *DataConsumer) cleanupAfterClosed(ctx context.Context) {
	c.sub.Unsubscribe()
	c.notifyClosed(ctx)
}

func (c *DataConsumer) syncDataProducer(dataProducer *DataProducer) {
	c.mu.Lock()
	c.data.DataProducerPaused = dataProducer.Paused()
	c.mu.Unlock()
}
