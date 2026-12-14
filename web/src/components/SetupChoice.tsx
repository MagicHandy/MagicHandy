import { createContext, useContext } from "react";

export const SetupChoiceGroupNameContext = createContext<string | undefined>(undefined);

export function SetupChoice({
  selected,
  title,
  detail,
  badge,
  disabled,
  name,
  onSelect,
}: {
  selected: boolean;
  title: string;
  detail: string;
  badge?: string;
  disabled?: boolean;
  name?: string;
  onSelect: () => void;
}) {
  const groupName = useContext(SetupChoiceGroupNameContext);
  return <label className="setup-choice" data-selected={selected} data-disabled={disabled || undefined}>
    <input type="radio" name={name ?? groupName} checked={selected} disabled={disabled} onChange={onSelect} />
    <span className="setup-choice-copy"><strong>{title}{badge && <span className="setup-badge">{badge}</span>}</strong><small>{detail}</small></span>
  </label>;
}
