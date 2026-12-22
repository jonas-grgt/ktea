package kadmin

import (
	tea "charm.land/bubbletea/v2"
	"github.com/jonas-grgt/ktea/async"
)

type CGroupLister interface {
	ListCGroups() tea.Msg
}

type ConsumerGroup struct {
	Name    string
	Members []GroupMember
}

type ConsumerGroupListingStartedMsg struct {
	Err            chan error
	ConsumerGroups chan []*ConsumerGroup
	// ReqID is set by the page that requested the listing, and copied into its result.
	ReqID async.ReqID
}

func (msg *ConsumerGroupListingStartedMsg) AwaitCompletion() tea.Msg {
	select {
	case groups := <-msg.ConsumerGroups:
		return ConsumerGroupsListedMsg{ConsumerGroups: groups, ReqID: msg.ReqID}
	case err := <-msg.Err:
		return ConsumerGroupListingErrorMsg{Err: err, ReqID: msg.ReqID}
	}
}

type ConsumerGroupsListedMsg struct {
	ConsumerGroups []*ConsumerGroup
	ReqID          async.ReqID
}

type ConsumerGroupListingErrorMsg struct {
	Err   error
	ReqID async.ReqID
}

func (ka *SaramaKafkaAdmin) ListCGroups() tea.Msg {
	// buffered, the listing must not block when its result is never awaited
	errChan := make(chan error, 1)
	groupsChan := make(chan []*ConsumerGroup, 1)

	go ka.doListConsumerGroups(groupsChan, errChan)

	return ConsumerGroupListingStartedMsg{Err: errChan, ConsumerGroups: groupsChan}
}

func (ka *SaramaKafkaAdmin) doListConsumerGroups(groupsChan chan []*ConsumerGroup, errorChan chan error) {
	MaybeIntroduceLatency()
	if listGroupResponse, err := ka.admin.ListConsumerGroups(); err != nil {
		errorChan <- err
	} else {
		var consumerGroups []*ConsumerGroup
		var groupNames []string
		var groupByName = make(map[string]*ConsumerGroup)

		for name, _ := range listGroupResponse {
			consumerGroup := ConsumerGroup{Name: name}
			consumerGroups = append(consumerGroups, &consumerGroup)
			groupByName[name] = &consumerGroup
			groupNames = append(groupNames, name)
		}

		describeConsumerGroupResponse, err := ka.admin.DescribeConsumerGroups(groupNames)
		if err != nil {
			errorChan <- err
			return
		}

		for _, groupDescription := range describeConsumerGroupResponse {
			group := groupByName[groupDescription.GroupId]
			var groupMembers []GroupMember
			for _, m := range groupDescription.Members {
				member := GroupMember{}
				member.MemberId = m.MemberId
				member.ClientId = m.ClientId
				member.ClientHost = m.ClientHost
				groupMembers = append(groupMembers, member)
			}
			group.Members = groupMembers
		}
		groupsChan <- consumerGroups
	}
}
