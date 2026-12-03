package binmon

import "encoding/binary"

// Event is a decoded unsolicited message. Use a type switch on the result of
// [DecodeEvent]: [Stopped], [Resumed], [Jam], [CheckpointHit],
// [RegistersEvent] or [UnknownEvent].
type Event interface{ isEvent() }

// Stopped: the CPU stopped (a hit, a step, a command that holds it).
type Stopped struct{ PC uint16 }

// Resumed: the CPU runs again.
type Resumed struct{ PC uint16 }

// Jam: the CPU executed a KIL/JAM opcode at PC.
type Jam struct{ PC uint16 }

// CheckpointHit describes a checkpoint (Hit is true when it just stopped
// the CPU).
type CheckpointHit struct{ Checkpoint Checkpoint }

// RegistersEvent carries the registers, sent when the CPU stops.
type RegistersEvent struct{ Registers []RegisterValue }

// UnknownEvent is an event type this package does not decode.
type UnknownEvent struct {
	Type uint8
	Body []byte
}

func (Stopped) isEvent()        {}
func (Resumed) isEvent()        {}
func (Jam) isEvent()            {}
func (CheckpointHit) isEvent()  {}
func (RegistersEvent) isEvent() {}
func (UnknownEvent) isEvent()   {}

// DecodeEvent decodes an event message. A known type with a malformed body is
// an error wrapping [ErrMalformed]; an unknown type is an [UnknownEvent].
func DecodeEvent(m Message) (Event, error) {
	switch m.Type {
	case EvStopped, EvResumed, EvJam:
		if len(m.Body) < 2 {
			return nil, malformed("event %#02x body is %d bytes", m.Type, len(m.Body))
		}
		pc := binary.LittleEndian.Uint16(m.Body)
		switch m.Type {
		case EvStopped:
			return Stopped{pc}, nil
		case EvResumed:
			return Resumed{pc}, nil
		}
		return Jam{pc}, nil
	case EvCheckpointInfo:
		cp, err := ParseCheckpoint(m.Body)
		if err != nil {
			return nil, err
		}
		return CheckpointHit{cp}, nil
	case EvRegisters:
		regs, err := ParseRegisters(m.Body)
		if err != nil {
			return nil, err
		}
		return RegistersEvent{regs}, nil
	}
	return UnknownEvent{Type: m.Type, Body: m.Body}, nil
}
