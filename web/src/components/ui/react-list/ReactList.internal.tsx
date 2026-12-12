import { Portal } from "@ark-ui/react";
import type { EmojiClickData } from "emoji-picker-react";
import throttle from "lodash/throttle";
import dynamic from "next/dynamic";
import { useEffect, useMemo, useState, useSyncExternalStore } from "react";

import { Button } from "@/components/ui/button";
import { ReactionAddIcon } from "@/components/ui/icons/Reaction";
import * as Popover from "@/components/ui/popover";
import { reactList } from "@/styled-system/recipes";
import { useDisclosure } from "@/utils/useDisclosure";
import { useHydrated } from "@/utils/useHydrated";

const REACTION_THROTTLE = 180;

const EmojiPicker = dynamic(() => import("./ReactionPicker"), { ssr: false });

export type ReactListItem = {
  emoji: string;
  count: number;
  hasReacted: boolean;
  reactedBy: string[];
};

export type ReactListProps = {
  isLoggedIn: boolean;
  pendingEmojis?: ReadonlySet<string>;
  reactions: ReactListItem[];
  onReactExisting: (emoji: string) => void | Promise<void>;
  onReactPicker: (emoji: string) => void | Promise<void>;
};

export function ReactList({
  isLoggedIn,
  pendingEmojis = new Set(),
  reactions,
  onReactExisting,
  onReactPicker,
}: ReactListProps) {
  const styles = reactList();
  const isHydrated = useHydrated();

  return (
    <div className={styles.root}>
      {reactions.map((reaction) => {
        const pending = pendingEmojis.has(reaction.emoji);

        return (
          <ReactTrigger
            key={reaction.emoji}
            reaction={reaction}
            disabled={!isLoggedIn || pending}
            pending={pending}
            isHydrated={isHydrated}
            onClick={onReactExisting}
          />
        );
      })}

      {isLoggedIn && <ReactionPickerTrigger onSelect={onReactPicker} />}
    </div>
  );
}

type ReactionProps = {
  reaction: ReactListItem;
  disabled: boolean;
  pending: boolean;
  isHydrated: boolean;
  onClick: (emoji: string) => void | Promise<void>;
};

function ReactTrigger({
  reaction,
  disabled,
  pending,
  isHydrated,
  onClick,
}: ReactionProps) {
  const styles = reactList();
  const [count, setCount] = useState(reaction.count);
  const [direction, setDirection] = useState(1);

  useEffect(() => {
    setCount(reaction.count);
  }, [reaction.count]);

  const handleClick = useMemo(
    () =>
      throttle(() => {
        if (disabled) {
          return;
        }

        if (reaction.hasReacted) {
          setDirection(-1);
          setCount((previous) => Math.max(0, previous - 1));
        } else {
          setDirection(1);
          setCount((previous) => previous + 1);
        }
        void onClick(reaction.emoji);
      }, REACTION_THROTTLE),
    [disabled, onClick, reaction.emoji, reaction.hasReacted],
  );

  useEffect(() => () => handleClick.cancel(), [handleClick]);

  if (count === 0) {
    return null;
  }

  const buttonLabel = `${reaction.emoji}: ${reaction.reactedBy.join(", ")}`;

  return (
    <Button
      unstyled
      className={styles.trigger}
      disabled={disabled}
      aria-busy={pending || undefined}
      aria-pressed={reaction.hasReacted}
      onClick={handleClick}
      title={buttonLabel}
    >
      {reaction.emoji}
      <span
        key={count}
        className={styles.count}
        data-animated={isHydrated}
        data-direction={direction}
      >
        {count}
      </span>
    </Button>
  );
}

type ReactionPickerTriggerProps = {
  onSelect: (emoji: string) => void | Promise<void>;
};

function ReactionPickerTrigger({ onSelect }: ReactionPickerTriggerProps) {
  const styles = reactList();
  const { isOpen, onToggle, onClose } = useDisclosure();

  function handleSelect(event: EmojiClickData) {
    void onSelect(event.emoji);
    onClose();
  }

  return (
    <Popover.Root
      lazyMount
      open={isOpen}
      positioning={{
        gutter: 12,
        overflowPadding: 12,
        fitViewport: true,
        placement: "bottom",
        flip: true,
      }}
      onInteractOutside={onClose}
      onEscapeKeyDown={onClose}
    >
      <Popover.Trigger type="button" onClick={onToggle} asChild>
        <Button
          unstyled
          className={styles.picker}
          aria-label="Add reaction"
          title="Add reaction"
        >
          <ReactionAddIcon />
        </Button>
      </Popover.Trigger>

      <Portal>
        <Popover.Positioner minW="0">
          <Popover.Content
            aria-label="Choose a reaction"
            // Reserve space before the lazy picker loads so it can flip on first open.
            // Short viewports must still leave enough room on either side of the trigger.
            minH="[min(320px, calc(50dvh - 48px))]"
            padding="0"
            bgColor="transparent"
            border="none"
            boxShadow={"none" as any}
          >
            <Popover.Arrow>
              <Popover.ArrowTip />
            </Popover.Arrow>

            <EmojiPicker onEmojiClick={handleSelect} />
          </Popover.Content>
        </Popover.Positioner>
      </Portal>
    </Popover.Root>
  );
}
