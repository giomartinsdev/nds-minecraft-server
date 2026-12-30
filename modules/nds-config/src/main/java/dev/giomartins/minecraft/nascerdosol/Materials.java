package dev.giomartins.minecraft.nascerdosol;

import org.bukkit.Material;
import org.bukkit.block.BlockType;

/**
 * Converts a {@link Material} into a material that can be PUT in a slot.
 *
 * <p>In Bukkit, "exists" and "is an item" are different things. The mined-block
 * ranking comes from the world, and the game stores the BLOCK that was broken —
 * {@code CARROTS} (the crop), {@code POTATOES}, {@code BEETROOTS}, {@code FIRE},
 * {@code KELP_PLANT}. Those names are valid {@link Material} values, so
 * {@code matchMaterial} accepts them, but {@code new ItemStack(CARROTS)} throws
 * {@code IllegalArgumentException: CARROTS isn't an item}.
 *
 * <p>The damage is not "an ugly icon": the exception would bubble through
 * {@code stack()} and take down the whole {@code build} loop, so the player sees
 * the menu close instead of open. Nearly every survival player has a farm in the
 * ranking, which is why the block list looked like it "did not render".
 *
 * <p>The conversion is the one the game itself does: the item that is left when
 * the block is harvested. Harvesting a carrot gives a carrot, beetroot gives
 * seeds, cave vines give glow berries. A block with no item form at all (fire,
 * tall kelp) has no equivalent — it becomes {@code BARRIER}, the same "I cannot
 * draw this" signal used elsewhere in the plugin.
 */
public final class Materials {

    private Materials() {}

    /**
     * The equivalent item material, or {@code BARRIER} when there is none.
     *
     * <p>Returning {@code BARRIER} instead of {@code null} is deliberate: the
     * caller needs a usable material, and a {@code null} leaking into
     * {@code new ItemStack} would trade one exception for another.
     */
    public static Material toItem(Material material) {
        if (material == null) {
            return Material.BARRIER;
        }
        try {
            if (material.isItem()) {
                return material;
            }
            BlockType block = material.asBlockType();
            if (block != null && block.hasItemType()) {
                Material item = block.getItemType().asMaterial();
                if (item != null && item.isItem()) {
                    return item;
                }
            }
        } catch (RuntimeException e) {
            // Legacy or unregistered material: not a reason to take the screen down.
            return Material.BARRIER;
        }
        return Material.BARRIER;
    }
}
