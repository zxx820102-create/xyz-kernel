package main

import (
	"maps"
	"time"

	core "github.com/zxx820102-create/xyz-kernel/kernel"
)

func loadWarmBounties(path string) (*core.CareBountyBook, error) {
	book, err := core.LoadStateJSON(path, func(b *core.CareBountyBook) bool {
		return b.Bounties != nil && b.Balances != nil
	})
	if err != nil {
		return nil, err
	}
	// Seed only an absent file. An existing empty book may already have a balance.
	if book != nil {
		if err := book.CheckBountyBook(); err != nil {
			return nil, err
		}
		return book, nil
	}
	book = core.NewCareBountyBook()
	if err := book.CreditChecked("我", 100.0); err != nil {
		return nil, err
	}
	now := time.Now().Unix()
	_, err = book.PostBounty("我", warmDemoBountyTitle, 30.0, now, now+86400*7, 3600)
	return book, err
}

func loadWarmGuild(path string) (*core.ExplorationGuild, error) {
	tasks, err := core.LoadStateJSON(path, func(tasks *map[string]*core.GuildTask) bool {
		if *tasks == nil {
			return false
		}
		for _, task := range *tasks {
			if task == nil {
				return false
			}
		}
		return true
	})
	if err != nil {
		return nil, err
	}
	guild, err := core.NewExplorationGuild("138亿年宇宙生命与星际疗愈", "interdisciplinary", "我")
	if err != nil {
		return nil, err
	}
	guild.JoinMember("同行者", core.RoleResearcher, false)
	guild.JoinMember("AI搭档", core.RoleAICopilot, true)
	if tasks != nil {
		guild.Tasks = *tasks
	}
	if len(guild.Tasks) == 0 {
		_, err = guild.AssignTask(warmDemoGuildTitle, "同行者", "双盲对照无显著差异")
	}
	return guild, err
}

// Stage mutations under the route lock. A failed save must not require a
// second, potentially failing read to restore the last in-memory snapshot.
func stageWarmBounty(book *core.CareBountyBook) *core.CareBountyBook {
	return &core.CareBountyBook{Balances: maps.Clone(book.Balances), Bounties: maps.Clone(book.Bounties)}
}

func stageWarmTask(guild *core.ExplorationGuild, id string) *core.ExplorationGuild {
	next := *guild
	next.Tasks = maps.Clone(guild.Tasks)
	if task := guild.Tasks[id]; task != nil {
		copyTask := *task
		next.Tasks[id] = &copyTask
	}
	return &next
}
