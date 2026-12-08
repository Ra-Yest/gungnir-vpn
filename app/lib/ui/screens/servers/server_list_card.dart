import 'package:flutter/material.dart';
import 'package:gungnir_api/gungnir_api.dart' as pb;

import '../../../core/theme/tokens.dart';
import '../../../l10n/app_localizations.dart';
import '../../components/components.dart';
import 'servers_grouping.dart';

/// Compact 2-line server entry card displaying `CountryFlag`, cleaned remarks,
/// combined subtitle (`description · N узлов · geo/IP`), `LatencyChip`,
/// and favorite toggle button.
class ServerListCard extends StatelessWidget {
  const ServerListCard({
    super.key,
    required this.server,
    required this.isSelected,
    required this.streamerMode,
    this.isPinnedPool = false,
    this.onTap,
    this.onToggleFavorite,
    this.onDeleteManual,
  });

  final pb.ServerSummary server;
  final bool isSelected;
  final bool streamerMode;
  final bool isPinnedPool;
  final VoidCallback? onTap;
  final VoidCallback? onToggleFavorite;
  final VoidCallback? onDeleteManual;

  @override
  Widget build(BuildContext context) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final AppPalette palette = AppPalette.of(context);
    final TextTheme textTheme = Theme.of(context).textTheme;

    final bool isStub = server.serverClass == pb.ServerClass.SERVER_CLASS_STUB;
    final bool isPool = server.serverClass == pb.ServerClass.SERVER_CLASS_POOL;
    final String effectiveCountry = resolveServerCountryCode(server);
    final String cleanRemarks = stripFlagEmojis(server.remarks);

    final String title = isPool
        ? formatPoolTitle(server.remarks, autoLabel: l10n.nodeAutoLabel)
        : (cleanRemarks.isNotEmpty ? cleanRemarks : server.entryId);

    final String? formattedExitIp = server.exitIp.trim().isNotEmpty
        ? (streamerMode ? maskIpAddress(server.exitIp) : server.exitIp.trim())
        : null;

    final String geoCode = server.geoCountryCode.trim().isNotEmpty
        ? server.geoCountryCode.trim().toUpperCase()
        : '';
    final String geoSummary = <String>[
      if (geoCode.isNotEmpty) geoCode,
      if (formattedExitIp != null) formattedExitIp,
    ].join(' ');

    final String subtitle = <String>[
      if (server.description.trim().isNotEmpty) server.description.trim(),
      if (isPool && server.nodeCount > 0)
        l10n.serversNodeCount(server.nodeCount),
      if (isStub) l10n.serversStubBadge,
      if (geoSummary.isNotEmpty) geoSummary,
    ].join(' · ');

    return Material(
      color: isSelected ? palette.surfaceHi : palette.surface,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(AppTokens.radiusCard),
        side: BorderSide(
          color: isSelected
              ? palette.accent
              : (isPinnedPool ? palette.info : palette.outline),
          width: AppTokens.outlineWidth,
        ),
      ),
      clipBehavior: Clip.antiAlias,
      child: InkWell(
        onTap: isStub ? null : onTap,
        hoverColor: palette.surfaceHi,
        child: Padding(
          padding: const EdgeInsets.symmetric(
            horizontal: AppTokens.space12,
            vertical: AppTokens.space8,
          ),
          child: Row(
            children: <Widget>[
              if (isPool && effectiveCountry.isEmpty)
                Icon(
                  Icons.auto_awesome,
                  size: 18,
                  color: palette.accent,
                )
              else
                CountryFlag(
                  countryCode: effectiveCountry,
                  size: 20,
                  fallbackIcon: isStub ? Icons.block_outlined : Icons.public,
                ),
              const SizedBox(width: AppTokens.space8),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  mainAxisSize: MainAxisSize.min,
                  children: <Widget>[
                    Text(
                      title,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: textTheme.bodyMedium?.copyWith(
                        color: isStub ? palette.textDim : palette.text,
                        fontWeight: isSelected || isPool
                            ? FontWeight.w600
                            : FontWeight.w500,
                      ),
                    ),
                    if (server.isManual)
                      Text(l10n.manualServerBadge,
                          style: textTheme.labelSmall
                              ?.copyWith(color: palette.accentText)),
                    if (subtitle.isNotEmpty) ...<Widget>[
                      const SizedBox(height: 2),
                      Text(
                        subtitle,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: AppTokens.tabularFigures(
                          (textTheme.bodySmall ?? const TextStyle()).copyWith(
                            color: isStub ? palette.warnText : palette.textDim,
                          ),
                        ),
                      ),
                    ],
                  ],
                ),
              ),
              const SizedBox(width: AppTokens.space8),
              if (!isStub)
                LatencyChip(
                  latencyMs: server.latencyMs > 0 ? server.latencyMs : null,
                  compact: true,
                ),
              if (!isStub && onToggleFavorite != null) ...<Widget>[
                const SizedBox(width: AppTokens.space4),
                IconButton(
                  onPressed: onToggleFavorite,
                  tooltip: server.isFavorite
                      ? l10n.serversRemoveFavoriteTooltip
                      : l10n.serversAddFavoriteTooltip,
                  padding: EdgeInsets.zero,
                  constraints: const BoxConstraints(
                    minWidth: 36,
                    minHeight: 36,
                  ),
                  icon: Icon(
                    server.isFavorite ? Icons.star : Icons.star_border,
                    size: 18,
                    color: server.isFavorite ? palette.warn : palette.textDim,
                  ),
                ),
              ],
              if (server.isManual && onDeleteManual != null)
                IconButton(
                    key: ValueKey<String>('manual-delete-${server.entryId}'),
                    onPressed: onDeleteManual,
                    tooltip: l10n.manualServerDelete,
                    icon: Icon(Icons.delete_outline, color: palette.danger)),
            ],
          ),
        ),
      ),
    );
  }
}
