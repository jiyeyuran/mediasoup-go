package mediasoup

// Stats is one record returned by GetStats. Use a type switch to inspect
// concrete records such as *TransportStats, *OutboundRtpStats and *CodecStats.
type Stats interface {
	GetBaseStats() BaseStats
}

// BaseStats identifies a record and its collection time in milliseconds.
type BaseStats struct {
	Id        string `json:"id"`
	Type      string `json:"type"`
	Timestamp int64  `json:"timestamp"`
}

func (s BaseStats) GetBaseStats() BaseStats { return s }

type CertificateStats struct {
	BaseStats
	Fingerprint          string `json:"fingerprint"`
	FingerprintAlgorithm string `json:"fingerprintAlgorithm"`
	Base64Certificate    string `json:"base64Certificate"`
}

type DataConsumerStats struct {
	BaseStats
	Label          string    `json:"label"`
	Protocol       string    `json:"protocol"`
	SctpStreamId   *uint16   `json:"sctpStreamId,omitempty"`
	SctpState      SctpState `json:"sctpState,omitempty"`
	MessagesSent   uint64    `json:"messagesSent"`
	BytesSent      uint64    `json:"bytesSent"`
	BufferedAmount uint32    `json:"bufferedAmount"`
}

type DataProducerStats struct {
	BaseStats
	Label            string    `json:"label"`
	Protocol         string    `json:"protocol"`
	SctpStreamId     *uint16   `json:"sctpStreamId,omitempty"`
	SctpState        SctpState `json:"sctpState,omitempty"`
	MessagesReceived uint64    `json:"messagesReceived"`
	BytesReceived    uint64    `json:"bytesReceived"`
}

type InboundRtpStats struct {
	BaseStats
	TransportId                  string            `json:"transportId"`
	CodecId                      string            `json:"codecId"`
	Ssrc                         uint32            `json:"ssrc"`
	Kind                         MediaKind         `json:"kind"`
	RemoteId                     string            `json:"remoteId,omitempty"`
	Mid                          string            `json:"mid,omitempty"`
	Rid                          string            `json:"rid,omitempty"`
	RtxSsrc                      *uint32           `json:"rtxSsrc,omitempty"`
	PacketsReceived              uint64            `json:"packetsReceived"`
	BytesReceived                uint64            `json:"bytesReceived"`
	HeaderBytesReceived          uint64            `json:"headerBytesReceived"`
	PacketsLost                  int64             `json:"packetsLost"`
	FractionLost                 float64           `json:"fractionLost"`
	Jitter                       float64           `json:"jitter"`
	PacketsDiscarded             uint64            `json:"packetsDiscarded"`
	PacketsFailedDecryption      uint64            `json:"packetsFailedDecryption"`
	RetransmittedPacketsReceived *uint64           `json:"retransmittedPacketsReceived,omitempty"`
	RetransmittedBytesReceived   *uint64           `json:"retransmittedBytesReceived,omitempty"`
	PacketsRepaired              uint64            `json:"packetsRepaired"`
	NackCount                    uint64            `json:"nackCount"`
	PliCount                     uint64            `json:"pliCount"`
	FirCount                     uint64            `json:"firCount"`
	LastPacketReceivedTimestamp  *int64            `json:"lastPacketReceivedTimestamp,omitempty"`
	VoiceActivityFlag            *bool             `json:"voiceActivityFlag,omitempty"`
	Score                        byte              `json:"score"`
	RecvBitrate                  uint64            `json:"recvBitrate"`
	RecvBitrateByLayer           map[string]uint64 `json:"recvBitrateByLayer,omitempty"`
}

type OutboundRtpStats struct {
	BaseStats
	TransportId              string    `json:"transportId"`
	CodecId                  string    `json:"codecId"`
	Ssrc                     uint32    `json:"ssrc"`
	Kind                     MediaKind `json:"kind"`
	RemoteId                 string    `json:"remoteId,omitempty"`
	Mid                      string    `json:"mid,omitempty"`
	Rid                      string    `json:"rid,omitempty"`
	RtxSsrc                  *uint32   `json:"rtxSsrc,omitempty"`
	Active                   bool      `json:"active"`
	ScalabilityMode          string    `json:"scalabilityMode,omitempty"`
	LastPacketSentTimestamp  *int64    `json:"lastPacketSentTimestamp,omitempty"`
	VoiceActivityFlag        *bool     `json:"voiceActivityFlag,omitempty"`
	PacketsSent              uint64    `json:"packetsSent"`
	BytesSent                uint64    `json:"bytesSent"`
	HeaderBytesSent          uint64    `json:"headerBytesSent"`
	RetransmittedPacketsSent uint64    `json:"retransmittedPacketsSent"`
	RetransmittedBytesSent   uint64    `json:"retransmittedBytesSent"`
	PacketsDiscardedOnSend   uint64    `json:"packetsDiscardedOnSend"`
	BytesDiscardedOnSend     uint64    `json:"bytesDiscardedOnSend"`
	NackCount                uint64    `json:"nackCount"`
	PliCount                 uint64    `json:"pliCount"`
	FirCount                 uint64    `json:"firCount"`
	Score                    byte      `json:"score"`
	SendBitrate              uint64    `json:"sendBitrate"`
}

type RemoteInboundRtpStats struct {
	BaseStats
	TransportId               string    `json:"transportId"`
	CodecId                   string    `json:"codecId"`
	Ssrc                      uint32    `json:"ssrc"`
	Kind                      MediaKind `json:"kind"`
	LocalId                   string    `json:"localId"`
	PacketsReceived           uint64    `json:"packetsReceived"`
	PacketsLost               int64     `json:"packetsLost"`
	FractionLost              float64   `json:"fractionLost"`
	ReportsReceived           uint64    `json:"reportsReceived"`
	Jitter                    float64   `json:"jitter"`
	RoundTripTime             *float64  `json:"roundTripTime,omitempty"`
	TotalRoundTripTime        *float64  `json:"totalRoundTripTime,omitempty"`
	RoundTripTimeMeasurements *uint64   `json:"roundTripTimeMeasurements,omitempty"`
}

type RemoteOutboundRtpStats struct {
	BaseStats
	TransportId               string    `json:"transportId"`
	CodecId                   string    `json:"codecId"`
	Ssrc                      uint32    `json:"ssrc"`
	Kind                      MediaKind `json:"kind"`
	LocalId                   string    `json:"localId"`
	PacketsSent               uint64    `json:"packetsSent"`
	BytesSent                 uint64    `json:"bytesSent"`
	RemoteTimestamp           *int64    `json:"remoteTimestamp,omitempty"`
	ReportsSent               uint64    `json:"reportsSent"`
	RoundTripTime             *float64  `json:"roundTripTime,omitempty"`
	TotalRoundTripTime        *float64  `json:"totalRoundTripTime,omitempty"`
	RoundTripTimeMeasurements *uint64   `json:"roundTripTimeMeasurements,omitempty"`
}

type CodecStats struct {
	BaseStats
	TransportId string `json:"transportId"`
	PayloadType byte   `json:"payloadType"`
	MimeType    string `json:"mimeType"`
	ClockRate   uint32 `json:"clockRate"`
	Channels    *byte  `json:"channels,omitempty"`
	SdpFmtpLine string `json:"sdpFmtpLine,omitempty"`
}

type SctpTransportStats struct {
	BaseStats
	TransportId              string    `json:"transportId"`
	State                    SctpState `json:"state"`
	SmoothedRoundTripTime    *float64  `json:"smoothedRoundTripTime,omitempty"`
	CongestionWindow         uint64    `json:"congestionWindow"`
	ReceiverWindow           uint32    `json:"receiverWindow"`
	Mtu                      uint32    `json:"mtu"`
	UnackData                uint64    `json:"unackData"`
	PacketsSent              uint64    `json:"packetsSent"`
	PacketsReceived          uint64    `json:"packetsReceived"`
	MessagesSent             uint64    `json:"messagesSent"`
	MessagesReceived         uint64    `json:"messagesReceived"`
	RetransmittedPacketsSent uint64    `json:"retransmittedPacketsSent"`
	RetransmittedBytesSent   uint64    `json:"retransmittedBytesSent"`
}

type TransportStats struct {
	BaseStats
	PacketsReceived               uint64    `json:"packetsReceived"`
	PacketsSent                   uint64    `json:"packetsSent"`
	BytesReceived                 uint64    `json:"bytesReceived"`
	BytesSent                     uint64    `json:"bytesSent"`
	RecvBitrate                   uint64    `json:"recvBitrate"`
	SendBitrate                   uint64    `json:"sendBitrate"`
	RtpBytesReceived              uint64    `json:"rtpBytesReceived"`
	RtpBytesSent                  uint64    `json:"rtpBytesSent"`
	RecvRtpBitrate                uint64    `json:"recvRtpBitrate"`
	SendRtpBitrate                uint64    `json:"sendRtpBitrate"`
	RetransmittedRtpBytesReceived uint64    `json:"retransmittedRtpBytesReceived"`
	RetransmittedRtpBytesSent     uint64    `json:"retransmittedRtpBytesSent"`
	RecvRetransmittedRtpBitrate   uint64    `json:"recvRetransmittedRtpBitrate"`
	SendRetransmittedRtpBitrate   uint64    `json:"sendRetransmittedRtpBitrate"`
	ProbationRtpBytesSent         uint64    `json:"probationRtpBytesSent"`
	SendProbationRtpBitrate       uint64    `json:"sendProbationRtpBitrate"`
	AvailableOutgoingBitrate      *uint64   `json:"availableOutgoingBitrate,omitempty"`
	AvailableIncomingBitrate      *uint64   `json:"availableIncomingBitrate,omitempty"`
	RoundTripTime                 *float64  `json:"roundTripTime,omitempty"`
	IceRole                       string    `json:"iceRole,omitempty"`
	IceLocalUsernameFragment      string    `json:"iceLocalUsernameFragment,omitempty"`
	IceState                      IceState  `json:"iceState,omitempty"`
	SelectedTupleId               string    `json:"selectedTupleId,omitempty"`
	SelectedTupleChanges          *uint32   `json:"selectedTupleChanges,omitempty"`
	DtlsState                     DtlsState `json:"dtlsState,omitempty"`
	DtlsRole                      string    `json:"dtlsRole,omitempty"`
	TlsVersion                    string    `json:"tlsVersion,omitempty"`
	DtlsCipher                    string    `json:"dtlsCipher,omitempty"`
	TlsGroup                      string    `json:"tlsGroup,omitempty"`
	LocalCertificateId            string    `json:"localCertificateId,omitempty"`
	RemoteCertificateId           string    `json:"remoteCertificateId,omitempty"`
	SrtpCipher                    string    `json:"srtpCipher,omitempty"`
	SctpState                     SctpState `json:"sctpState,omitempty"`
}

type TupleStats struct {
	BaseStats
	TransportId  string            `json:"transportId"`
	LocalAddress string            `json:"localAddress"`
	LocalPort    uint16            `json:"localPort"`
	RemoteIp     string            `json:"remoteIp"`
	RemotePort   uint16            `json:"remotePort"`
	Protocol     TransportProtocol `json:"protocol"`
	Rtcp         *bool             `json:"rtcp,omitempty"`
}
