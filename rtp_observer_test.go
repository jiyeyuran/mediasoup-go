package mediasoup

import (
	"context"
	"testing"

	FbsChannel "github.com/jiyeyuran/mediasoup-go/v2/internal/FBS/Channel"
	FbsRTC "github.com/jiyeyuran/mediasoup-go/v2/internal/FBS/RTC"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func TestRtpObserverPauseAndResume(t *testing.T) {
	router := createRouter(nil)

	o, _ := router.CreateActiveSpeakerObserver(nil)
	err := o.Pause()
	assert.NoError(t, err)
	assert.True(t, o.Paused())
	err = o.Resume()
	assert.NoError(t, err)
	assert.False(t, o.Paused())
}

func TestRtpOberverAddAndRemoveProducer(t *testing.T) {
	router := createRouter(nil)
	producer := createAudioProducer(createWebRtcTransport(router))

	o, _ := router.CreateActiveSpeakerObserver(nil)

	err := o.AddProducer(producer.Id())
	assert.NoError(t, err)

	err = o.RemoveProducer(producer.Id())
	assert.NoError(t, err)
}

func TestRtpObserverClose(t *testing.T) {
	t.Run("close normally", func(t *testing.T) {
		mymock := new(MockedHandler)
		defer mymock.AssertExpectations(t)

		mymock.On("OnClose", mock.IsType(context.Background())).Once()

		worker := newTestWorker()
		router := createRouter(worker)

		o, _ := router.CreateActiveSpeakerObserver(nil)
		o.OnClose(mymock.OnClose)

		err := o.Close()
		assert.NoError(t, err)
		assert.True(t, o.Closed())
	})

	t.Run("router closed", func(t *testing.T) {
		mymock := new(MockedHandler)
		defer mymock.AssertExpectations(t)

		mymock.On("OnClose", mock.IsType(context.Background())).Once()

		worker := newTestWorker()
		router := createRouter(worker)

		o, _ := router.CreateActiveSpeakerObserver(nil)
		o.OnClose(mymock.OnClose)

		router.Close()
		assert.True(t, o.Closed())
	})

	t.Run("worker closed", func(t *testing.T) {
		mymock := new(MockedHandler)
		defer mymock.AssertExpectations(t)

		mymock.On("OnClose", mock.IsType(context.Background())).Once()

		worker := newTestWorker()
		router := createRouter(worker)

		o, _ := router.CreateActiveSpeakerObserver(nil)
		o.OnClose(mymock.OnClose)

		worker.Close()

		assert.True(t, o.Closed())
	})
}

func TestRtpObserverNotification(t *testing.T) {
	mymock := new(MockedHandler)
	defer mymock.AssertExpectations(t)

	router := createRouter(nil)
	producer := createAudioProducer(createWebRtcTransport(router))

	speaker := AudioLevelObserverDominantSpeaker{Producer: producer}
	volumes := []AudioLevelObserverVolume{{Producer: producer, Volume: -10}}

	mymock.On("OnDominantSpeaker", speaker)
	mymock.On("OnSilence")
	// The notifications go through one queue in order, so the last one arriving
	// means the earlier ones did too.
	waitLastVolume := waitFor(mymock.On("OnVolume", volumes), 1)

	o, _ := router.CreateActiveSpeakerObserver(nil)
	o.OnDominantSpeaker(mymock.OnDominantSpeaker)
	o.OnSilence(mymock.OnSilence)
	o.OnVolume(mymock.OnVolume)

	o.channel.ProcessNotificationForTesting(&FbsChannel.ChannelNotificationT{
		HandlerId: o.Id(),
		Body: &FbsChannel.ChannelNotificationBodyT{
			Type: FbsChannel.ChannelNotificationBodyActiveSpeakerObserverDominantSpeaker,
			Value: &FbsRTC.ActiveSpeakerObserverDominantSpeakerNotificationT{
				ProducerId: speaker.Producer.Id(),
			},
		},
	})
	o.channel.ProcessNotificationForTesting(&FbsChannel.ChannelNotificationT{
		HandlerId: o.Id(),
		Body: &FbsChannel.ChannelNotificationBodyT{
			Type:  FbsChannel.ChannelNotificationBodyAudioLevelObserverSilence,
			Value: &FbsRTC.AudioLevelObserverSilenceNotificationT{},
		},
	})
	o.channel.ProcessNotificationForTesting(&FbsChannel.ChannelNotificationT{
		HandlerId: o.Id(),
		Body: &FbsChannel.ChannelNotificationBodyT{
			Type: FbsChannel.ChannelNotificationBodyAudioLevelObserverVolumes,
			Value: &FbsRTC.AudioLevelObserverVolumesNotificationT{
				Volumes: []*FbsRTC.AudioLevelObserverVolumeT{
					{ProducerId: volumes[0].Producer.Id(), Volume: volumes[0].Volume},
				},
			},
		},
	})

	waitLastVolume(t, "the rtp observer notifications")
}
