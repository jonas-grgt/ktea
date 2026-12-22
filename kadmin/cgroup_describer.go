package kadmin

import (
	"cmp"
	"errors"
	"fmt"
	"slices"

	"github.com/IBM/sarama"
)

const (
	GroupStateEmpty               = "Empty"
	GroupStateStable              = "Stable"
	GroupStatePreparingRebalance  = "PreparingRebalance"
	GroupStateCompletingRebalance = "CompletingRebalance"
	GroupStateDead                = "Dead"

	consumerProtocolType = "consumer"
)

// GroupDescription is the state of a consumer group as its coordinator reports it.
type GroupDescription struct {
	Name         string
	State        string
	ProtocolType string
	Members      []GroupMember
	// Err is why the group could not be described, the other fields are then unknown.
	Err error
}

// ResetBlockReason tells why the offsets of the group cannot be reset, "" when they can.
// Only an empty consumer group can be reset, everything else, also what is unknown, is blocked.
func ResetBlockReason(d GroupDescription) string {
	const kip848 = " Groups using the new consumer protocol (KIP-848) are not supported and can show up like this."

	switch {
	case d.Err != nil:
		if errors.Is(d.Err, sarama.ErrGroupAuthorizationFailed) {
			return "Not authorized to describe the group: the Describe permission on the group is missing."
		}
		return "The group could not be described: " + d.Err.Error()
	case d.State == GroupStateStable,
		d.State == GroupStatePreparingRebalance,
		d.State == GroupStateCompletingRebalance,
		len(d.Members) > 0:
		return fmt.Sprintf("The group has members (%d, state %s), its offsets cannot be reset. Stop all its "+
			"consumers, then refresh. Static members stay until their session times out: wait and refresh.",
			len(d.Members), cmp.Or(d.State, "unknown"))
	case d.State == GroupStateDead:
		return "The group is dead or does not exist." + kip848
	case d.State != GroupStateEmpty:
		return fmt.Sprintf("The group is in state %q, only an Empty group can be reset.", cmp.Or(d.State, "unknown")) + kip848
	case d.ProtocolType != "" && d.ProtocolType != consumerProtocolType:
		return fmt.Sprintf("The group uses the %q protocol, it is not a consumer group.", d.ProtocolType)
	}
	return ""
}

func toGroupDescription(d *sarama.GroupDescription) GroupDescription {
	description := GroupDescription{
		Name:         d.GroupId,
		State:        d.State,
		ProtocolType: d.ProtocolType,
	}
	if d.Err != sarama.ErrNoError {
		description.Err = d.Err
	}
	for _, m := range d.Members {
		member := GroupMember{
			MemberId:   m.MemberId,
			ClientId:   m.ClientId,
			ClientHost: m.ClientHost,
		}
		if m.GroupInstanceId != nil {
			member.InstanceId = *m.GroupInstanceId
		}
		description.Members = append(description.Members, member)
	}
	// members come from a map, keep them in the same order between refreshes
	slices.SortFunc(description.Members, func(a, b GroupMember) int {
		return cmp.Or(cmp.Compare(a.ClientId, b.ClientId), cmp.Compare(a.MemberId, b.MemberId))
	})
	return description
}

func (ka *SaramaKafkaAdmin) describeGroup(group string) GroupDescription {
	descriptions, err := ka.admin.DescribeConsumerGroups([]string{group})
	if err != nil {
		return GroupDescription{Name: group, Err: err}
	}
	for _, d := range descriptions {
		if d.GroupId == group {
			return toGroupDescription(d)
		}
	}
	return GroupDescription{Name: group, Err: fmt.Errorf("the broker did not describe group %s", group)}
}
