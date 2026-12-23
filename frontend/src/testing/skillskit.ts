import type { CatalogueSkill, GlobalSkill, SkillDetail, SkillInfo, SkillPersona, SkillsSnapshot } from "../skillsmodel.ts";

export const limits = { max_bytes: 256 * 1024 * 1024, max_files: 10000, max_file_bytes: 262144, max_description: 1536 };

export const skillOf = (id: string, extra: Partial<SkillInfo> = {}): SkillInfo => ({
  id, description: `Use when ${id} applies.`, source: "shipped", hash: `${id.length.toString(16).padStart(2, "0")}${"ab".repeat(31)}`, size: 1536,
  files: [{ path: "SKILL.md", size: 1536, script: false, unshown: "" }], ignored: [], origin: { kind: "shipped", detail: "", at: null, source: "", path: "", commit: "" }, modified: false, damaged: "", default_roles: [], enabled_for: [], ...extra,
});

export const detailOf = (skill: SkillInfo, text = `---\nname: ${skill.id}\ndescription: ${skill.description}\n---\nThe body of ${skill.id}.\n`): SkillDetail => ({
  ...skill, contents: [{ path: "SKILL.md", size: text.length, script: false, unshown: "", text }],
});

export function snapshotOf(skills: SkillInfo[], personas: SkillPersona[], catalogue: CatalogueSkill[] = []): SkillsSnapshot {
  return {
    limits,
    catalogue,
    personas,
    skills: skills.map((skill) => ({ ...skill, enabled_for: personas.filter((p) => p.enabled.includes(skill.id)).map((p) => p.id) })),
  };
}

export const smallChanges = skillOf("small-changes", { default_roles: ["builder", "devops"] });
export const testFirst = skillOf("test-first", { default_roles: ["builder"] });
export const reviewSecurity = skillOf("review-security", { default_roles: ["reviewer"] });
export const mine = skillOf("my-skill", { source: "installed", origin: { kind: "text", detail: "", at: "2026-12-03T10:00:00Z", source: "", path: "", commit: "" } });

export const dineshSkills: SkillPersona = { id: "dinesh", name: "Dinesh", role: "builder", enabled: ["small-changes", "test-first"] };
export const gilfoyleSkills: SkillPersona = { id: "gilfoyle", name: "Gilfoyle", role: "reviewer", enabled: ["review-security"] };

export const entryOf = (name: string, extra: Partial<CatalogueSkill> = {}): CatalogueSkill => ({
  name, source: "acme/skills", path: name, commit: "c".repeat(40), user_run: false, description: `Use when ${name} applies.`, roles: [], installed: false, ...extra,
});

export const globalOf = (name: string, extra: Partial<GlobalSkill> = {}): GlobalSkill => ({ name, damaged: "", in_library: false, in_catalogue: false, ...extra });

export const library = (catalogue: CatalogueSkill[] = []): SkillsSnapshot => snapshotOf([smallChanges, testFirst, reviewSecurity, mine], [dineshSkills, gilfoyleSkills], catalogue);
