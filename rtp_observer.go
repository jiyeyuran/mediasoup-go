package mediasoup

import (
	"context"
	"fmt"
	"log/slog"

	FbsChannel "github.com/jiyeyuran/mediasoup-go/v2/internal/FBS/Channel"
	FbsRTC "github.com/jiyeyuran/mediasoup-go/v2/internal/FBS/RTC"
	"github.com/jiyeyuran/mediasoup-go/v2/internal/channel"
)

type rtpObserverData struct {
	Id              string
	Type            RtpObserverType
	RouterId        string
	AppData         H
	GetProducerById func(string) *Producer
}

type RtpObserver struct {
	baseListener

	data                    *rtpObserverData
	sub                     *channel.Subscription
	logger                  *slog.Logger
	channel                 *channel.Channel
	paused                  bool
	closed                  bool
	dominantSpeakerHandlers listenerList[func(AudioLevelObserverDominantSpeaker)]
	volumeHandlers          listenerList[func([]AudioLevelObserverVolume)]
	silenceHandlers         listenerList[func()]
}

func newRtpObserver(channel *channel.Channel, logger *slog.Logger, data *rtpObserverData) *RtpObserver {
	r := &RtpObserver{
		channel: channel,
		logger:  logger.With("rtpObserverId", data.Id, "rtpObserverType", data.Type),
		data:    data,
	}
	r.handleWorkerNotifications()
	return r
}

func (r *RtpObserver) Id() string {
	return r.data.Id
}

func (r *RtpObserver) Type() RtpObserverType {
	return r.data.Type
}

func (r *RtpObserver) AppData() H {
	return r.data.AppData
}

func (r *RtpObserver) Paused() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()

	return r.paused
}

func (r *RtpObserver) Closed() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()

	return r.closed
}

func (r *RtpObserver) Close() error {
	return r.CloseContext(context.Background())
}

func (r *RtpObserver) CloseContext(ctx context.Context) error {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return nil
	}
	r.logger.DebugContext(ctx, "Close()")

	_, err := r.channel.Request(ctx, &FbsChannel.ChannelRequestT{
		HandlerId: r.data.RouterId,
		Body: &FbsChannel.ChannelRequestBodyT{
			Type: FbsChannel.ChannelRequestBodyRouterCloseRtpObserver,
			Value: &FbsRTC.RouterCloseRtpObserverRequestT{
				RtpObserverId: r.data.Id,
			},
		},
	})
	if err != nil {
		r.mu.Unlock()
		return err
	}
	r.closed = true
	r.mu.Unlock()

	r.cleanupAfterClosed(ctx)
	return nil
}

// Pause the RtpObserver.
func (r *RtpObserver) Pause() error {
	return r.PauseContext(context.Background())
}

func (r *RtpObserver) PauseContext(ctx context.Context) error {
	r.logger.DebugContext(ctx, "Pause()")

	r.mu.Lock()
	defer r.mu.Unlock()

	_, err := r.channel.Request(ctx, &FbsChannel.ChannelRequestT{
		Body: &FbsChannel.ChannelRequestBodyT{
			Type:  FbsChannel.ChannelRequestBodyRtpObserverPause,
			Value: &FbsRTC.RtpObserverPauseRequestT{},
		},
		HandlerId: r.Id(),
	})
	if err != nil {
		return err
	}
	r.paused = true
	return nil
}

// Resume the RtpObserver.
func (r *RtpObserver) Resume() error {
	return r.ResumeContext(context.Background())
}

func (r *RtpObserver) ResumeContext(ctx context.Context) error {
	r.logger.DebugContext(ctx, "Resume()")

	r.mu.Lock()
	defer r.mu.Unlock()

	_, err := r.channel.Request(ctx, &FbsChannel.ChannelRequestT{
		Body: &FbsChannel.ChannelRequestBodyT{
			Type:  FbsChannel.ChannelRequestBodyRtpObserverResume,
			Value: &FbsRTC.RtpObserverResumeRequestT{},
		},
		HandlerId: r.Id(),
	})
	if err != nil {
		return err
	}
	r.paused = false
	return nil
}

// AddProducer add a Producer to the RtpObserver.
func (r *RtpObserver) AddProducer(producerId string) error {
	return r.AddProducerContext(context.Background(), producerId)
}

func (r *RtpObserver) AddProducerContext(ctx context.Context, producerId string) error {
	r.logger.DebugContext(ctx, "AddProducer()")

	producer := r.data.GetProducerById(producerId)
	if producer == nil {
		return fmt.Errorf("%w: producer with id %q not found", ErrNotFound, producerId)
	}

	_, err := r.channel.Request(ctx, &FbsChannel.ChannelRequestT{
		HandlerId: r.Id(),
		Body: &FbsChannel.ChannelRequestBodyT{
			Type: FbsChannel.ChannelRequestBodyRtpObserverAddProducer,
			Value: &FbsRTC.RtpObserverAddProducerRequestT{
				ProducerId: producerId,
			},
		},
	})
	return err
}

// RemoveProducer remove a Producer from the RtpObserver.
func (r *RtpObserver) RemoveProducer(producerId string) error {
	return r.RemoveProducerContext(context.Background(), producerId)
}

func (r *RtpObserver) RemoveProducerContext(ctx context.Context, producerId string) error {
	r.logger.DebugContext(ctx, "RemoveProducer()")

	producer := r.data.GetProducerById(producerId)
	if producer == nil {
		return fmt.Errorf("%w: producer with id %q not found", ErrNotFound, producerId)
	}

	_, err := r.channel.Request(ctx, &FbsChannel.ChannelRequestT{
		HandlerId: r.Id(),
		Body: &FbsChannel.ChannelRequestBodyT{
			Type: FbsChannel.ChannelRequestBodyRtpObserverRemoveProducer,
			Value: &FbsRTC.RtpObserverRemoveProducerRequestT{
				ProducerId: producerId,
			},
		},
	})
	return err
}

// OnDominantSpeaker adds a listener on the "dominantspeaker" event, emitted by an
// active speaker observer. Call the returned function to remove the listener again.
func (r *RtpObserver) OnDominantSpeaker(listener func(AudioLevelObserverDominantSpeaker)) (removeListener func()) {
	return addListener(&r.mu, &r.dominantSpeakerHandlers, listener)
}

// OnVolume adds a listener on the "volumes" event, emitted by an audio level
// observer. Call the returned function to remove the listener again.
func (r *RtpObserver) OnVolume(listener func([]AudioLevelObserverVolume)) (removeListener func()) {
	return addListener(&r.mu, &r.volumeHandlers, listener)
}

// OnSilence adds a listener on the "silence" event, emitted by an audio level
// observer. Call the returned function to remove the listener again.
func (r *RtpObserver) OnSilence(listener func()) (removeListener func()) {
	return addListener(&r.mu, &r.silenceHandlers, listener)
}

func (r *RtpObserver) handleWorkerNotifications() {
	r.sub = r.channel.Subscribe(r.Id(), func(ctx context.Context, notification *FbsChannel.ChannelNotificationT) {
		switch event, body := notification.Body.Type, notification.Body; event {
		case FbsChannel.ChannelNotificationBodyActiveSpeakerObserverDominantSpeaker:
			notification := body.Value.(*FbsRTC.ActiveSpeakerObserverDominantSpeakerNotificationT)

			r.mu.RLock()
			handlers := r.dominantSpeakerHandlers.list()
			r.mu.RUnlock()

			producer := r.data.GetProducerById(notification.ProducerId)
			if producer == nil {
				break
			}

			for _, listener := range handlers {
				listener(AudioLevelObserverDominantSpeaker{
					Producer: producer,
				})
			}

		case FbsChannel.ChannelNotificationBodyAudioLevelObserverVolumes:
			notification := body.Value.(*FbsRTC.AudioLevelObserverVolumesNotificationT)

			r.mu.RLock()
			handlers := r.volumeHandlers.list()
			r.mu.RUnlock()

			volumes := make([]AudioLevelObserverVolume, 0, len(notification.Volumes))

			for _, volume := range notification.Volumes {
				producer := r.data.GetProducerById(volume.ProducerId)
				if producer == nil {
					continue
				}
				volumes = append(volumes, AudioLevelObserverVolume{
					Producer: producer,
					Volume:   volume.Volume,
				})
			}
			for _, listener := range handlers {
				listener(volumes)
			}

		case FbsChannel.ChannelNotificationBodyAudioLevelObserverSilence:
			r.mu.RLock()
			handlers := r.silenceHandlers.list()
			r.mu.RUnlock()
			for _, listener := range handlers {
				listener()
			}

		default:
			r.logger.Warn("ignoring unknown event in RtpObserver", "event", event)
		}
	})
}

func (r *RtpObserver) routerClosed(ctx context.Context) {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	r.closed = true
	r.mu.Unlock()
	r.logger.DebugContext(ctx, "routerClosed()")

	r.cleanupAfterClosed(ctx)
}

func (r *RtpObserver) cleanupAfterClosed(ctx context.Context) {
	r.sub.Unsubscribe()
	r.notifyClosed(ctx)
}
