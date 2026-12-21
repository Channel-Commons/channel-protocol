# frozen_string_literal: true

require "date"
require "pathname"
require "yaml"

# Check the repository's Markdown conventions, not arbitrary Markdown or remote URLs.
class RepositoryCheck
  SECTIONS = ["Problem", "Example", "Proposed change", "Alternatives", "Compatibility",
              "Security and privacy", "Evidence", "Review", "Decision", "Follow-up"].freeze
  RESOLVED = %w[accepted rejected withdrawn superseded].freeze
  FORMS = {
    "idea" => %w[problem example outcome],
    "clarification" => %w[location readings impact]
  }.freeze

  def initialize
    @errors = []
    @ids = {}
    @links = Hash.new { |hash, file| hash[file] = [] }
    @documents = {}
  end

  def run
    files = Dir.glob("**/*.md", File::FNM_DOTMATCH).reject { |f| f.start_with?(".git/") }
    files.each { |file| @documents[file] = read(file) }
    %w[README.md AGENTS.md CONTRIBUTING.md SECURITY.md GOVERNANCE.md CHANGELOG.md
       docs/context.md spec/README.md proposals/README.md proposals/TEMPLATE.md
       .github/pull_request_template.md].each do |file|
      error(file, "missing or empty document") if @documents[file].to_s.strip.empty?
    end
    @documents.each { |file, text| check_links(file, text) }
    Dir.glob("proposals/*.md").each do |file|
      next if file == "proposals/README.md"

      check_proposal(file, @documents.fetch(file))
    end
    FORMS.each { |name, ids| check_form(".github/ISSUE_TEMPLATE/#{name}.yml", ids) }
    check_workflow(".github/workflows/checks.yml")
    @errors.each { |message| warn message }
    return false unless @errors.empty?

    puts "Checked #{@documents.size} documents, #{@ids.size} proposals, issue forms and workflow."
    true
  end

  private

  def error(file, message)
    @errors << "#{file}: #{message}"
  end

  def read(file)
    unless File.file?(file) && File.realpath(file).start_with?(Dir.pwd + "/")
      error(file, "missing file or outside repository")
      return ""
    end
    File.read(file, encoding: "UTF-8")
  end

  def mapping(file, text)
    data = YAML.safe_load(text, aliases: false)
    return data if data.is_a?(Hash)

    error(file, "expected a YAML mapping")
    {}
  rescue Psych::Exception => e
    error(file, "invalid YAML: #{e.message}")
    {}
  end

  def without_examples(text)
    text.gsub(/^```[^\n]*\n.*?^```[ \t]*$/m) { |block| "\n" * block.count("\n") }
  end

  def anchors(file)
    without_examples(@documents.fetch(file, "")).lines.filter_map do |line|
      heading = line[/^[#]{1,6} +(.+)/, 1]
      heading&.strip&.downcase&.gsub(/[^\p{L}\p{N}_ -]/, "")&.tr(" ", "-")
    end
  end

  def check_links(file, text)
    without_examples(text).gsub(/<!--.*?-->/m) { |block| "\n" * block.count("\n") }.each_line.with_index(1) do |line, number|
      line.scan(/\[[^\]]*\]\(([^)\s]+)\)/).flatten.each do |link|
        next if link.match?(%r{\A(?:https?://|mailto:)}i)

        path, _, anchor = link.partition("#")
        target = path.empty? ? file : Pathname(File.dirname(file)).join(path).cleanpath.to_s
        if target.start_with?("/", "../") || !File.file?(target) || !File.realpath(target).start_with?(Dir.pwd + "/")
          error("#{file}:#{number}", "broken local link #{link}")
        elsif !anchor.empty? && !anchors(target).include?(anchor)
          error("#{file}:#{number}", "unknown heading #{link}")
        else
          @links[file] << target
        end
      end
    end
  end

  def check_proposal(file, text)
    match = text.match(/\A---\n(.*?)\n---\n(.*)\z/m)
    return error(file, "missing YAML front matter") unless match

    fields = mapping(file, match[1])
    id = fields["id"].to_s
    status = fields["status"]
    body = match[2].gsub(/<!--.*?-->/m, "")
    sections = body.split(/^## /).drop(1).to_h do |section|
      heading, _, content = section.partition("\n")
      [heading.strip, content.strip]
    end
    SECTIONS.each do |heading|
      error(file, "missing section #{heading}") unless sections.key?(heading)
    end
    if file == "proposals/TEMPLATE.md"
      error(file, "template must begin as draft") unless status == "draft"
      return
    end

    error(file, "duplicate proposal ID #{id} in #{@ids[id]}") if @ids.key?(id)
    @ids[id] = file
    unless id.match?(/\A[a-z][a-z0-9]*(?:-[a-z0-9]+)*\z/) && id == File.basename(file, ".md")
      error(file, "id must be a lowercase slug matching the filename")
    end
    unless @links["proposals/README.md"].include?(file)
      error(file, "add a link to this proposal in proposals/README.md")
    end
    error(file, "invalid proposal status") unless (RESOLVED + %w[draft in-review]).include?(status)
    title = body[/^# (.+)$/, 1].to_s.strip
    error(file, "give the proposal a title") if title.empty? || title == "Replace with a concise title"

    required = %w[Problem Example]
    required = SECTIONS - %w[Decision Follow-up] if %w[in-review accepted superseded].include?(status)
    required.each do |heading|
      error(file, "fill in #{heading}") if sections[heading].to_s.empty?
    end
    decision = sections["Decision"].to_s
    if RESOLVED.include?(status)
      date = decision[/\b\d{4}-\d{2}-\d{2}\b/]
      if !date || !Date.valid_date?(*date.split("-").map(&:to_i)) || !decision.match?(/[[:alpha:]]/)
        error(file, "record the decision with a valid date, name and reason")
      end
    elsif !decision.empty?
      error(file, "leave Decision empty until resolved")
    end
    return unless status == "superseded"

    successors = decision.scan(/\]\((?:\.\/)?([a-z][a-z0-9-]*\.md)\)/).flatten
    unless successors.any? { |name| name != File.basename(file) && @documents.key?("proposals/#{name}") }
      error(file, "link the successor proposal in Decision")
    end
  end

  def check_form(file, ids)
    form = mapping(file, read(file))
    %w[name description].each do |key|
      error(file, "missing #{key}") if form[key].to_s.strip.empty?
    end
    body = form["body"]
    return error(file, "expected a list of form fields") unless body.is_a?(Array)

    return error(file, "invalid form element") unless body.all? { |item| item.is_a?(Hash) }

    fields = body.reject { |item| item["type"] == "markdown" }
    error(file, "expected form fields #{ids.join(', ')}") unless fields.map { |item| item["id"] } == ids
    fields.each do |item|
      valid = %w[input textarea].include?(item["type"]) && item["attributes"].is_a?(Hash) &&
              !item["attributes"]["label"].to_s.strip.empty? && item["validations"] == { "required" => true }
      error(file, "invalid required field #{item['id']}") unless valid
    end
  end

  def check_workflow(file)
    config = mapping(file, read(file))
    events = config["on"]
    unless events.is_a?(Hash) && events.key?("pull_request") && events["pull_request"].nil? &&
           (events.keys - %w[pull_request push]).empty?
      error(file, "run on every pull_request without privileged triggers")
    end
    unless config["permissions"] == { "contents" => "read" }
      error(file, "expected read-only permissions")
    end
    jobs = config["jobs"]
    job = jobs["check"] if jobs.is_a?(Hash)
    unless job.is_a?(Hash) && jobs.keys == ["check"] && !job.key?("permissions") && job["steps"].is_a?(Array)
      return error(file, "expected a check job inheriting workflow permissions")
    end
    steps = job["steps"].grep(Hash)
    steps.filter_map { |step| step["uses"] }.each do |action|
      error(file, "pin #{action} to a full commit") unless action.to_s.match?(/@[0-9a-f]{40}\z/)
    end
    checkout = steps.find { |step| step["uses"].to_s.start_with?("actions/checkout@") }
    unless checkout && checkout["with"].is_a?(Hash) && checkout["with"]["persist-credentials"] == false
      error(file, "checkout must disable credential persistence")
    end
    %w[check rehearse].each do |command|
      error(file, "missing #{command} command") unless steps.any? { |s| s["run"] == "ruby scripts/#{command}.rb" }
    end
  end
end

Dir.chdir(File.expand_path("..", __dir__))
exit(RepositoryCheck.new.run ? 0 : 1)
