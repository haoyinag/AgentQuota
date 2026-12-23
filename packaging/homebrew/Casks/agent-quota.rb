cask "agent-quota" do
  version "0.6.4"
  sha256 "076f0ae007c0ef9050737076c971530f1f3747d174fc7fc8eaeed9a0c7ba332f"

  url "https://github.com/haoyinag/AgentQuota/releases/download/v#{version}/AgentQuota-macos-universal.dmg",
      verified: "github.com/haoyinag/AgentQuota/"
  name "Agent Quota"
  desc "Lightweight native multi-AI Coding Agent quota and balance monitor"
  homepage "https://haoyinag.github.io/AgentQuota/"

  livecheck do
    url :url
    strategy :github_latest
  end

  depends_on macos: ">= :monterey"

  app "AgentQuota.app"

  uninstall launchctl: "com.agent-quota",
            signal:    ["TERM", "agent-quota"]

  zap trash: [
    "~/Library/Application Support/agent-quota",
    "~/Library/LaunchAgents/com.agent-quota.plist",
  ]

  caveats <<~EOS
    AgentQuota.app is ad-hoc signed without an Apple Developer notarization certificate.
    If macOS Gatekeeper blocks the first launch, run:
      xattr -cr /Applications/AgentQuota.app && open /Applications/AgentQuota.app
  EOS
end
