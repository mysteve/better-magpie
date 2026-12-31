// The visual parts of LeiBox's Vanilla BotAvatarsScene and ThinkingOrbsScene.
// Keep the renderers inside these two leaves. The host owns visibility and focus.
import { render } from "preact";
import { BotAvatar } from "bot-avatars";
import { ThinkingOrb } from "thinking-orbs";

export function bots(node, paused) {
  render(<div className="bot-demo-panel">
    <BotAvatar className="bot-demo-companion" type="cat" shading="plastic" state="sleeping" size="var(--lb-peer)" paused />
    <div className="bot-demo-avatar">
      <BotAvatar type="clover" state="default" shading="fabric" face="eyes" size="100%" paused={paused} />
    </div>
    <BotAvatar className="bot-demo-companion" type="star" state="default" size="var(--lb-peer)" paused />
  </div>, node);
}

export function companion(node, paused) {
  render(<BotAvatar type="clover" shading="fabric" face="eyes" size={48}
    state={paused ? "default" : "working"} paused={paused} />, node);
}

export function searching(node, color) {
  render(<ThinkingOrb aria-hidden="true" state="searching" size={20} color={color} theme="light" />, node);
}

export function destroy(node) {
  render(null, node);
}
