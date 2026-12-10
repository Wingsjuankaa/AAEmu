package lab

import "time"

// RuntimeActionTiming is observer metadata for a matched, nonreplayed action ACK.
// All elapsed clocks share this owner's monotonic origin. The interval includes
// request planning, transport, World application and Go queue/validation costs;
// it is not isolated network RTT or client input-to-render latency. UTC is only
// an anchor for joining the existing application phase windows.
type RuntimeActionTiming struct {
	RequestCreatedNS int64     `json:"request_created_ns"`
	FrameReadNS      int64     `json:"frame_read_ns"`
	AckHandleNS      int64     `json:"ack_handle_ns"`
	AckValidatedNS   int64     `json:"ack_validated_ns"`
	RequestUTC       time.Time `json:"request_utc"`
	AckUTC           time.Time `json:"ack_utc"`
	ClockOrdered     bool      `json:"clock_ordered"`
}

func makeRuntimeActionTiming(started time.Time, requested time.Duration, received time.Time, handled, validated time.Duration) RuntimeActionTiming {
	read := received.Sub(started)
	return RuntimeActionTiming{
		RequestCreatedNS: int64(requested), FrameReadNS: int64(read), AckHandleNS: int64(handled), AckValidatedNS: int64(validated),
		RequestUTC: started.Add(requested).UTC(), AckUTC: started.Add(validated).UTC(),
		ClockOrdered: requested >= 0 && requested <= read && read <= handled && handled <= validated,
	}
}
