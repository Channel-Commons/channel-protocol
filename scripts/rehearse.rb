# frozen_string_literal: true

require "fileutils"
require "open3"
require "rbconfig"
require "tmpdir"

# Run the actual command in a disposable copy. No Git metadata or network required.
def expect(label, failure = nil)
  output, status = Open3.capture2e(RbConfig.ruby, "scripts/check.rb")
  ok = failure ? (status.exitstatus == 1 && output.include?(failure)) : status.success?
  abort "#{label}: expected #{failure || 'success'}\n#{output}" unless ok

  puts "PASS #{label}"
end

def replace(file, before, after)
  original = File.read(file)
  abort "#{file}: missing rehearsal marker #{before}" unless original.include?(before)

  File.write(file, original.sub(before, after))
  return unless block_given?

  begin
    yield
  ensure
    File.write(file, original)
  end
end

def exercise
  expect("fresh copy")
  File.open("README.md", "a") { |f| f.puts "\nEditorial correction." }
  expect("editorial correction without proposal")
  replace("README.md", "Editorial correction.", "[bad link](missing.md)") do
    expect("broken link", "README.md:")
  end
  replace("README.md", "Editorial correction.", "[bad anchor](README.md#missing-heading)") do
    expect("broken heading", "unknown heading")
  end

  file = "proposals/trial-review.md"
  text = File.read("proposals/TEMPLATE.md")
             .sub("short-description", "trial-review")
             .sub("Replace with a concise title", "Trial review reminder")
  sections = {
    "Problem" => "A reviewer can overlook an open objection.",
    "Example" => "A reminder should show the reviewer which objection remains.",
    "Proposed change" => "Ask the reviewer to link the response before closing.",
    "Alternatives" => "Keep the existing manual reminder.",
    "Compatibility" => "No provider behavior changes.",
    "Security and privacy" => "Do not link private feedback.",
    "Evidence" => "Compare two reviews with a known missing response.",
    "Review" => "A reviewer would prefer fewer prompts."
  }
  sections.each do |heading, content|
    text.sub!("## #{heading}\n", "## #{heading}\n\n#{content}\n")
  end
  File.write(file, text)
  expect("missing index entry", "add a link to this proposal")
  File.open("proposals/README.md", "a") { |f| f.puts "\n[Trial](trial-review.md)" }
  expect("local draft without issue")
  replace(file, "id: trial-review", "id: wrong-id") { expect("wrong file name", "matching the filename") }
  replace(file, "status: draft", "status: !ruby/object:Object {}") do
    expect("unsafe YAML rejected", "invalid YAML")
  end
  replace(file, "status: draft", "status: released") { expect("invalid status", "invalid proposal status") }
  replace(file, "status: draft", "status: accepted") { expect("missing decision", "record the decision") }
  replace(file, "status: draft", "status: in-review")
  replace(file, sections.fetch("Evidence"), "") { expect("missing evidence", "fill in Evidence") }
  replace(file, "## Compatibility", "## Other") { expect("missing section", "missing section Compatibility") }
  expect("repaired review")
  duplicate = "proposals/trial-duplicate.md"
  FileUtils.cp(file, duplicate)
  expect("duplicate ID", "duplicate proposal ID")
  File.delete(duplicate)

  replace(file, "status: in-review", "status: rejected")
  replace(file, "## Decision\n", "## Decision\n\n2026-01-01. Trial reviewer declined due to cost.\n")
  expect("recorded rejection")
  replace(file, "2026-01-01", "2026-02-30") { expect("invalid decision date", "valid date") }
  replace(file, "status: rejected", "status: superseded") { expect("missing successor", "link the successor") }
  replace(file, "status: rejected", "status: draft") { expect("premature decision", "leave Decision empty") }
  replace(file, "status: rejected", "status: accepted")
  replace(file, "declined due to cost.", "accepted for this rehearsal only. [Draft](../spec/trial.md)")
  expect("broken decision reference", "broken local link ../spec/trial.md")
  File.write("spec/trial.md", "# Trial draft\n\n[Result](../docs/integrations/trial.md)\n")
  File.write("docs/integrations/trial.md", <<~MD)
    # Synthetic trial
    Revision trial-1. Expected a reminder. Observed one reminder.
    Missing negative case. Next action is to test an empty review.
    [Decision](../../proposals/trial-review.md#decision)
  MD
  expect("draft and evidence linked")
  replace(".github/ISSUE_TEMPLATE/idea.yml", "required: true", "required: false") do
    expect("invalid issue form", "invalid required field")
  end
  workflow = ".github/workflows/checks.yml"
  replace(workflow, "persist-credentials: false", "persist-credentials: true") do
    expect("checkout credentials", "disable credential persistence")
  end
  replace(workflow, "contents: read", "contents: write") { expect("write access", "read-only permissions") }
  replace(workflow, "pull_request:", "pull_request_target:") { expect("privileged trigger", "without privileged") }
  replace(workflow, "jobs:", "jobs: [") { expect("malformed workflow", "invalid YAML") }
  replace(workflow, "ruby/setup-ruby@", "ruby/setup-ruby@main # ") do
    expect("unpinned action", "full commit")
  end
  expect("all repairs")
end

root = File.expand_path("..", __dir__)
Dir.mktmpdir("channel-rehearsal-") do |temp|
  Dir.chdir(root) do
    files = Dir.glob("**/*.md", File::FNM_DOTMATCH).reject { |file| file.start_with?(".git/") }
    files.concat(Dir.glob(".github/**/*.yml")) .concat(Dir.glob("reference/{deploy,examples,store,testbed}/**/*.{json,go}")) << "scripts/check.rb"
    files.each do |file|
      target = File.join(temp, file)
      FileUtils.mkdir_p(File.dirname(target))
      FileUtils.cp(file, target)
    end
  end
  Dir.chdir(temp) { exercise }
end
