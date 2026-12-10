package companions

import "sync"

type scriptTemplate []ChatLine

var offlineBankVI = map[string][]scriptTemplate{
	"stack5": {
		{
			{Pet: "shiba", Text: "Cao 5 tầng rồi, chân mình hơi run!"},
			{Pet: "cat", Text: "Đứng im nào, áo choàng cầu vồng đang đẹp."},
			{Pet: "bunny", Text: "Đừng ai hắt xì nha..."},
		},
		{
			{Pet: "owl", Text: "Từ tầng này nhìn thấy cả sao luôn!"},
			{Pet: "frog", Text: "Mình ở dưới đỡ cả team đó mấy bạn."},
		},
		{
			{Pet: "cat", Text: "Đỉnh cao pixel là đây chứ đâu!"},
			{Pet: "shiba", Text: "Giữ thăng bằng đi Mochi ơi!"},
		},
	},
	"cape": {
		{
			{Pet: "cat", Text: "Áo choàng Aurora bật rồi, nhìn ngầu chưa?"},
			{Pet: "owl", Text: "Lấp lánh chói cả kính thiên văn của tôi."},
		},
		{
			{Pet: "bunny", Text: "Mochi mặc áo choàng nhìn như siêu anh hùng ấy!"},
			{Pet: "cat", Text: "Chuyện, mèo tím chuẩn hệ cực quang mà."},
		},
	},
	"generating": {
		{
			{Pet: "shiba", Text: "Chạy nhanh lên nào! Cố lên cố lên!"},
			{Pet: "cat", Text: "Đang có sóng aurora, để mình tiếp sức cho."},
		},
		{
			{Pet: "frog", Text: "Token tuôn ra như suối luôn kìa."},
			{Pet: "owl", Text: "Trật tự để người ta code xong đã nào."},
		},
		{
			{Pet: "bunny", Text: "Nhìn đèn viền phát sáng thích ghê!"},
			{Pet: "shiba", Text: "Xong phát này thưởng mình đi dạo nhé!"},
		},
	},
	"done": {
		{
			{Pet: "shiba", Text: "Xong rồi! Test thử xem xanh không nào!"},
			{Pet: "frog", Text: "Xanh hết thì mình đi ngủ tiếp."},
		},
		{
			{Pet: "cat", Text: "Nhìn ổn đấy, xứng đáng nghỉ tay uống trà."},
			{Pet: "bunny", Text: "Ủng hộ hai tai luôn!"},
		},
	},
	"high_context": {
		{
			{Pet: "owl", Text: "Context sắp đầy rồi kìa, cẩn thận compact!"},
			{Pet: "cat", Text: "Nặng đầu rồi, dọn bớt không tụi mình tụt FPS mất."},
		},
		{
			{Pet: "frog", Text: "Ôi context nóng quá, nhảy xuống ao hạ nhiệt đây."},
			{Pet: "shiba", Text: "Hay thử /compact một phát cho nhẹ máy đi!"},
		},
	},
	"day_night": {
		{
			{Pet: "owl", Text: "Đổi bầu trời rồi, đẹp hẳn ra!"},
			{Pet: "bunny", Text: "Đèn lồng và lửa trại nhìn ấm áp ghê."},
		},
		{
			{Pet: "frog", Text: "Sáng tối gì mình vẫn chill bên cái ao nhỏ."},
			{Pet: "cat", Text: "Đêm mới là lúc cực quang tỏa sáng nhất."},
		},
	},
	"pet": {
		{
			{Pet: "bunny", Text: "Hihi nhột quá, vuốt nữa đi!"},
			{Pet: "shiba", Text: "Ủa còn mình nữa chứ!"},
		},
		{
			{Pet: "cat", Text: "Được rồi, cho phép bạn nựng thêm 3 giây."},
			{Pet: "frog", Text: "Ếch cũng thích được gãi đầu mà."},
		},
	},
	"self_stack": {
		{
			{Pet: "shiba", Text: "Lên vai mình đi, mình đỡ hết cho!"},
			{Pet: "frog", Text: "Đầu mình thành cái ghế hồi nào vậy..."},
		},
		{
			{Pet: "cat", Text: "Xếp nhanh lên, chừa tầng 5 cho mình chốt!"},
			{Pet: "bunny", Text: "Ở trên này êm ghê, gió mát nữa~"},
		},
		{
			{Pet: "owl", Text: "Càng cao càng dễ soi bug từ trên xuống."},
			{Pet: "shiba", Text: "Giữ thăng bằng nha cả nhà ơi!"},
		},
	},
	"dismount": {
		{
			{Pet: "cat", Text: "Hạ cánh nghệ thuật! Chấm 10 điểm đi."},
			{Pet: "shiba", Text: "Nhào lộn đỉnh quá Mochi ơi!"},
		},
		{
			{Pet: "frog", Text: "Cuối cùng vai mình cũng được tự do..."},
			{Pet: "bunny", Text: "Lát nữa tụi mình xếp lại nha!"},
		},
	},
	"highfive": {
		{
			{Pet: "shiba", Text: "Đập tay phát lấy hên code không bug!"},
			{Pet: "bunny", Text: "Yay! Tim bay tứ tung luôn nè!"},
		},
		{
			{Pet: "owl", Text: "Cú chào buổi trực đêm nhé."},
			{Pet: "frog", Text: "Ừm, cứ chill thôi bạn hiền."},
		},
	},
	"zoomies": {
		{
			{Pet: "shiba", Text: "Vùuuuu! Ai đuổi kịp mình không?!"},
			{Pet: "frog", Text: "Chạy chậm thôi bụi bay vào ao tôi."},
		},
		{
			{Pet: "bunny", Text: "Ủa ai bật chế độ tăng tốc vậy?!"},
			{Pet: "cat", Text: "Hấp tấp quá, mất hết khí chất."},
		},
	},
	"trick:cat": {
		{
			{Pet: "cat", Text: "Dịch chuyển cực quang! Bất ngờ chưa?"},
			{Pet: "owl", Text: "Vừa thấy ở đây đã biến đi đâu rồi..."},
		},
	},
	"trick:shiba": {
		{
			{Pet: "shiba", Text: "Xoay tít mù tạo bão cổ vũ đây!"},
			{Pet: "bunny", Text: "Cẩn thận chóng mặt đó Yuzu ơi!"},
		},
	},
	"trick:frog": {
		{
			{Pet: "frog", Text: "Ếch nhảy vọt! Tùm một phát đầy bong bóng."},
			{Pet: "cat", Text: "Đừng bắn nước lên lông tím của tôi."},
		},
	},
	"trick:owl": {
		{
			{Pet: "owl", Text: "Bay lơ lửng thả sao đêm xuống nè."},
			{Pet: "bunny", Text: "Đẹp quá, như bầu trời thu nhỏ ấy!"},
		},
	},
	"trick:bunny": {
		{
			{Pet: "bunny", Text: "Nhảy ba nhịp rải hoa anh đào đây~"},
			{Pet: "shiba", Text: "Thơm mùi mùa xuân quá Mimi ơi!"},
		},
	},
	"trick": {
		{
			{Pet: "shiba", Text: "Đỉnh quá! Làm lại lần nữa đi!"},
			{Pet: "cat", Text: "Cũng tạm, nhưng chưa bằng áo choàng của mình."},
		},
	},
	"compaction": {
		{
			{Pet: "cat", Text: "Vừa compact xong, nhẹ đầu hẳn ra!"},
			{Pet: "shiba", Text: "Rộng chỗ rồi, chiến tiếp thôi nào!"},
		},
		{
			{Pet: "frog", Text: "Dọn dẹp gọn gàng thế này mới dễ thở."},
			{Pet: "bunny", Text: "Context sạch bong kin kít luôn~"},
		},
	},
	"swarm_running": {
		{
			{Pet: "shiba", Text: "Đàn ong Swarm đang chạy song song kìa!"},
			{Pet: "cat", Text: "Đông vui phết, nhưng tụi mình vẫn dễ thương nhất."},
		},
		{
			{Pet: "owl", Text: "Nhiều worker cùng lúc quá, để mình quan sát phụ."},
			{Pet: "bunny", Text: "Cố lên các bạn ong nhé!"},
		},
	},
	"side_chat_running": {
		{
			{Pet: "owl", Text: "Đang mở cả Side Chat /btw nữa à? Đa nhiệm ghê!"},
			{Pet: "shiba", Text: "Một tay hai việc, chất quá chủ nhân!"},
		},
	},
	"quota_low": {
		{
			{Pet: "owl", Text: "Quota 5h sắp chạm đáy rồi kìa, cẩn thận nha!"},
			{Pet: "cat", Text: "Tiết kiệm từng prompt thôi kẻo hết xăng."},
		},
	},
	"model_switch": {
		{
			{Pet: "frog", Text: "Ủa vừa đổi sang model mới hả?"},
			{Pet: "shiba", Text: "Thử xem model mới chạy bốc cỡ nào nào!"},
		},
	},
	"speed_burst": {
		{
			{Pet: "shiba", Text: "Chạy trên 100 tok/s luôn! Vùuuuuu!"},
			{Pet: "cat", Text: "Nhanh quá muốn bay cả áo choàng của mình."},
		},
	},
	"tool_running": {
		{
			{Pet: "owl", Text: "Agent đang chạy tool rồi, để mình soi xem có gì."},
			{Pet: "frog", Text: "Ngồi chờ tool chạy xong là chân ái."},
		},
	},
	"step_error": {
		{
			{Pet: "bunny", Text: "Ơ có lỗi đỏ rồi... đừng lo, bình tĩnh sửa nha!"},
			{Pet: "shiba", Text: "Không sao hết, fix một phát là xanh lại ngay!"},
		},
	},
	"error_recovered": {
		{
			{Pet: "shiba", Text: "Sửa xong lỗi rồi! Xanh mượt luôn đỉnh quá!"},
			{Pet: "cat", Text: "Đúng đẳng cấp, áo choàng cầu vồng vỗ tay!"},
		},
		{
			{Pet: "bunny", Text: "Yay hết lỗi đỏ rồi, nhẹ cả người~"},
			{Pet: "owl", Text: "Bug đã biến mất khỏi radar."},
		},
	},
	"health_break": {
		{
			{Pet: "bunny", Text: "Code hăng quá rồi, uống ngụm nước với tụi mình nha!"},
			{Pet: "shiba", Text: "Đứng dậy vươn vai 30 giây cho khỏe nào!"},
		},
		{
			{Pet: "frog", Text: "Nghỉ mắt chút nhìn lá sen xanh cho dịu nè."},
			{Pet: "owl", Text: "Nhắc nhở sức khỏe: giãn cơ cổ vai gáy thôi."},
		},
	},
	"boost": {
		{
			{Pet: "shiba", Text: "Bật chế độ /boost rồi! Hào quang tối đa!"},
			{Pet: "cat", Text: "Năng lượng tràn trề, bung hết sức thôi!"},
		},
		{
			{Pet: "owl", Text: "Deep-thinking Boost kích hoạt — để tụi mình tiếp sức."},
			{Pet: "bunny", Text: "Tia sét lấp lánh đẹp quá đi~"},
		},
	},
	"periodic": {
		{
			{Pet: "frog", Text: "Ngồi nhìn bạn gõ code mà buồn ngủ ghê..."},
			{Pet: "shiba", Text: "Này, phải cổ vũ chứ sao lại ngáp!"},
		},
		{
			{Pet: "cat", Text: "Thử kéo tụi mình xếp chồng 5 tầng xem sao."},
			{Pet: "bunny", Text: "Cho mình đứng tầng trên cho êm nha."},
		},
		{
			{Pet: "owl", Text: "Mình vừa soi thấy một bug nhỏ đâu đó quanh đây."},
			{Pet: "cat", Text: "Im lặng, để chủ nhân tự tìm mới vui."},
		},
		{
			{Pet: "shiba", Text: "Uống ngụm nước đi bạn ơi, code lâu quá rồi!"},
			{Pet: "bunny", Text: "Cốc trà bên cạnh vẫn còn bốc khói nè."},
		},
		{
			{Pet: "frog", Text: "Ốp la, lá sen hôm nay tươi phết."},
			{Pet: "owl", Text: "Mũ pháp sư của tôi mới gọi là đỉnh."},
		},
		{
			{Pet: "bunny", Text: "Kéo mình ra gần gốc cây chơi đi~"},
			{Pet: "shiba", Text: "Còn mình thích ngồi cạnh đống lửa trại!"},
		},
	},
}

var offlineBankEN = map[string][]scriptTemplate{
	"stack5": {
		{
			{Pet: "shiba", Text: "Five high! My paws are wobbling!"},
			{Pet: "cat", Text: "Hold still, my rainbow cape looks majestic."},
			{Pet: "bunny", Text: "Nobody sneeze, please..."},
		},
		{
			{Pet: "owl", Text: "I can almost touch the stars up here!"},
			{Pet: "frog", Text: "Meanwhile I'm carrying the whole tower."},
		},
	},
	"cape": {
		{
			{Pet: "cat", Text: "Aurora cape deployed. Admire the pixels."},
			{Pet: "owl", Text: "It's blinding my telescope lens!"},
		},
		{
			{Pet: "bunny", Text: "Mochi looks like a tiny superhero!"},
			{Pet: "cat", Text: "Naturally. Purple cats own the aurora."},
		},
	},
	"generating": {
		{
			{Pet: "shiba", Text: "Go go go! Tokens are flying!"},
			{Pet: "cat", Text: "Channeling maximum aurora energy."},
		},
		{
			{Pet: "frog", Text: "Look at that speed meter climb."},
			{Pet: "owl", Text: "Shh, let the magic compile in peace."},
		},
	},
	"done": {
		{
			{Pet: "shiba", Text: "All done! Hope the tests stay green!"},
			{Pet: "frog", Text: "If they pass, it's nap time."},
		},
		{
			{Pet: "cat", Text: "Clean work. Time for a quick stretch."},
			{Pet: "bunny", Text: "Seconding that with both ears!"},
		},
	},
	"high_context": {
		{
			{Pet: "owl", Text: "Context window is getting cozy in here..."},
			{Pet: "shiba", Text: "Maybe /compact before we run out of room!"},
		},
		{
			{Pet: "frog", Text: "Context's heating up—heading to the pond."},
			{Pet: "cat", Text: "Even my cape feels heavy past 80%."},
		},
	},
	"day_night": {
		{
			{Pet: "owl", Text: "Sky shift! Best part of the day."},
			{Pet: "bunny", Text: "The lantern and campfire look so cozy."},
		},
		{
			{Pet: "frog", Text: "Day or night, the pond stays peaceful."},
			{Pet: "cat", Text: "Nighttime is prime aurora cape weather."},
		},
	},
	"pet": {
		{
			{Pet: "bunny", Text: "Hehe, gentle boops please!"},
			{Pet: "shiba", Text: "Hey, pet me next!"},
		},
		{
			{Pet: "cat", Text: "You may grant me three more seconds of pets."},
			{Pet: "frog", Text: "Frogs enjoy headpats too, you know."},
		},
	},
	"self_stack": {
		{
			{Pet: "shiba", Text: "Hop on my shoulders, I've got the base!"},
			{Pet: "frog", Text: "When did my head become furniture..."},
		},
		{
			{Pet: "cat", Text: "Save the 5th floor—that's my aurora throne."},
			{Pet: "bunny", Text: "Ooh, it's so breezy up here!"},
		},
	},
	"dismount": {
		{
			{Pet: "cat", Text: "Flawless flip landing. Ten out of ten."},
			{Pet: "shiba", Text: "Whoa, stick that landing!"},
		},
		{
			{Pet: "frog", Text: "My shoulders are finally free..."},
			{Pet: "bunny", Text: "Let's build another tower soon!"},
		},
	},
	"highfive": {
		{
			{Pet: "shiba", Text: "High-five for zero-bug deploys!"},
			{Pet: "bunny", Text: "Yay! Hearts everywhere!"},
		},
		{
			{Pet: "owl", Text: "Night-watch salute, partner."},
			{Pet: "frog", Text: "Stay chill, my winged friend."},
		},
	},
	"zoomies": {
		{
			{Pet: "shiba", Text: "Nyoooom! Bet you can't catch me!"},
			{Pet: "frog", Text: "Slow down, you're kicking dust into my pond."},
		},
	},
	"trick:cat": {
		{
			{Pet: "cat", Text: "Aurora blink! Now you see me, now you don't."},
			{Pet: "owl", Text: "Show-off... impressive though."},
		},
	},
	"trick:shiba": {
		{
			{Pet: "shiba", Text: "Turbo cheer spin! Let's gooo!"},
			{Pet: "bunny", Text: "Don't get dizzy, Yuzu!"},
		},
	},
	"trick:frog": {
		{
			{Pet: "frog", Text: "Mega frog leap—splash of bubbles."},
			{Pet: "cat", Text: "Watch it, don't splash my purple fur."},
		},
	},
	"trick:owl": {
		{
			{Pet: "owl", Text: "Hovering high, raining starlight."},
			{Pet: "bunny", Text: "So sparkly and dreamy!"},
		},
	},
	"trick:bunny": {
		{
			{Pet: "bunny", Text: "Triple hop sakura shower~"},
			{Pet: "shiba", Text: "Springtime vibes right on the composer!"},
		},
	},
	"trick": {
		{
			{Pet: "shiba", Text: "Whoa, do that trick again!"},
			{Pet: "cat", Text: "Not bad—still not as flashy as my cape."},
		},
	},
	"compaction": {
		{
			{Pet: "cat", Text: "Fresh compaction! So much breathing room now."},
			{Pet: "shiba", Text: "Clean slate—let's keep rolling!"},
		},
	},
	"swarm_running": {
		{
			{Pet: "shiba", Text: "Swarm workers are buzzing in parallel!"},
			{Pet: "cat", Text: "Busy hive, though we're still the cutest team."},
		},
	},
	"side_chat_running": {
		{
			{Pet: "owl", Text: "Running a Side Chat too? Peak multitasking."},
			{Pet: "shiba", Text: "Two threads at once—impressive!"},
		},
	},
	"quota_low": {
		{
			{Pet: "owl", Text: "Heads up—5h model quota is getting low!"},
			{Pet: "cat", Text: "Make every prompt count."},
		},
	},
	"model_switch": {
		{
			{Pet: "frog", Text: "Ooh, fresh model selected."},
			{Pet: "shiba", Text: "Let's see how fast this one flies!"},
		},
	},
	"speed_burst": {
		{
			{Pet: "shiba", Text: "Over 100 tok/s! Nyoooom!"},
			{Pet: "cat", Text: "Careful, you'll blow my rainbow cape off!"},
		},
	},
	"tool_running": {
		{
			{Pet: "owl", Text: "Agent's running a tool—watching through my scope."},
			{Pet: "frog", Text: "Tool time is prime chill time."},
		},
	},
	"step_error": {
		{
			{Pet: "bunny", Text: "Uh-oh, hit a snag—you've got this!"},
			{Pet: "shiba", Text: "Shake it off, next run goes green!"},
		},
	},
	"error_recovered": {
		{
			{Pet: "shiba", Text: "Error squashed! Back to green—let's go!"},
			{Pet: "cat", Text: "Clean recovery. My rainbow cape salutes you."},
		},
		{
			{Pet: "bunny", Text: "Yay, no more red errors!"},
			{Pet: "owl", Text: "Bug cleared from my telescope view."},
		},
	},
	"health_break": {
		{
			{Pet: "bunny", Text: "Hydration check! Grab a sip of water with us~"},
			{Pet: "shiba", Text: "Stand up and stretch those shoulders for 30s!"},
		},
		{
			{Pet: "frog", Text: "Rest your eyes on the calm pond for a moment."},
			{Pet: "owl", Text: "Pomodoro chime: posture & water break time."},
		},
	},
	"boost": {
		{
			{Pet: "shiba", Text: "/boost engaged! Maximum power-up aura!"},
			{Pet: "cat", Text: "Overclocking the aurora energy—let's go!"},
		},
	},
	"periodic": {
		{
			{Pet: "frog", Text: "Watching you type is weirdly relaxing..."},
			{Pet: "shiba", Text: "Hey, stay awake and cheer!"},
		},
		{
			{Pet: "cat", Text: "Dare you to stack all five of us."},
			{Pet: "bunny", Text: "Put me near the top where it's breezy!"},
		},
		{
			{Pet: "owl", Text: "Spotted a wild semicolon through my scope."},
			{Pet: "cat", Text: "Quiet, let them enjoy the hunt."},
		},
		{
			{Pet: "shiba", Text: "Hydration check! Grab a sip of water."},
			{Pet: "bunny", Text: "The little teacup is still steaming too."},
		},
		{
			{Pet: "frog", Text: "Fresh lotus hat day."},
			{Pet: "owl", Text: "Nothing beats a starlight wizard hat."},
		},
	},
}

type fallbackPicker struct {
	mu     sync.Mutex
	recent map[string]int
}

func newFallbackPicker() *fallbackPicker {
	return &fallbackPicker{recent: map[string]int{}}
}

func (f *fallbackPicker) pick(lang, event, actor string) []ChatLine {
	bank := offlineBankVI
	if lang == "en" {
		bank = offlineBankEN
	}
	keyEvent := event
	var list []scriptTemplate
	if actor != "" {
		actorKey := event + ":" + actor
		if l := bank[actorKey]; len(l) > 0 {
			list = l
			keyEvent = actorKey
		}
	}
	if len(list) == 0 {
		list = bank[event]
	}
	if len(list) == 0 {
		list = bank["periodic"]
		keyEvent = "periodic"
	}
	key := lang + ":" + keyEvent

	f.mu.Lock()
	idx := f.recent[key] % len(list)
	f.recent[key] = idx + 1
	f.mu.Unlock()

	tmpl := list[idx]
	out := make([]ChatLine, len(tmpl))
	for i, ln := range tmpl {
		out[i] = ChatLine{
			Pet:        ln.Pet,
			Text:       ln.Text,
			DurationMs: computeDurationMs(ln.Text),
		}
	}
	return out
}
