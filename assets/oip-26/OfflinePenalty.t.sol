// SPDX-License-Identifier: LGPL-3.0-only
pragma solidity ^0.8.30;

import {Test} from "forge-std/Test.sol";
import {CrossReserve} from "src/CrossReserve.sol";
import {DelegationPool} from "src/DelegationPool.sol";
import {ProtocolReserve} from "src/ProtocolReserve.sol";
import {StakeHub} from "src/StakeHub.sol";
import {SystemBase} from "src/SystemBase.sol";
import {ValidatorSet} from "src/ValidatorSet.sol";
import {ValidatorSlash} from "src/ValidatorSlash.sol";
import {IDelegationPool} from "src/interfaces/IDelegationPool.sol";

/// @notice Exposes the pending flag on revisions that support deferred penalties.
interface IPendingPenalty {
    function isOfflinePenaltyPending(address operator) external view returns (bool);
}

contract OfflinePenaltyTest is Test, SystemBase {
    enum Profile {
        ZoneZero,
        Mainnet,
        Capped,
        Deferred
    }

    Profile private profile;
    ValidatorSlash private reports = ValidatorSlash(VALIDATOR_SLASH_ADDR);
    ValidatorSet private council = ValidatorSet(VALIDATOR_SET_ADDR);
    StakeHub private hub = StakeHub(payable(STAKE_HUB_ADDR));
    DelegationPool private pool = DelegationPool(payable(address(0x2001)));
    ProtocolReserve private reserve = ProtocolReserve(payable(address(0x2002)));
    address private constant OP = address(0x3001);
    address private constant OTHER = address(0x3002);
    address private constant V = address(0x4001);
    address private constant SECOND = address(0x4002);

    function setUp() public {
        profile = Profile(vm.envUint("OIP26_PROFILE"));
        vm.coinbase(address(this));
        vm.txGasPrice(0);
        vm.etch(address(hub), address(new StakeHub()).code);
        vm.etch(address(council), address(new ValidatorSet()).code);
        vm.etch(address(reports), address(new ValidatorSlash()).code);
        vm.etch(address(pool), address(new DelegationPool()).code);
        vm.etch(address(reserve), address(new ProtocolReserve()).code);
        CrossReserve cross = CrossReserve(payable(address(0x2003)));
        vm.etch(address(cross), address(new CrossReserve()).code);
        cross.initialize(address(this), address(pool));
        reserve.initialize(address(this), address(pool));
        pool.initialize(address(this), address(hub), address(cross), address(reserve), block.number + 1);
        pool.setPosaActivation(block.number + 1);
        vm.roll(block.number + 1);

        address[] memory operators = new address[](2);
        address[] memory validators = new address[](2);
        bytes[] memory keys = new bytes[](2);
        string[] memory ids = new string[](2);
        (operators[0], operators[1]) = (OP, OTHER);
        (validators[0], validators[1]) = (V, SECOND);
        (keys[0], keys[1]) = (new bytes(48), new bytes(48));
        keys[0][0] = 0x01;
        keys[1][0] = 0x02;
        (ids[0], ids[1]) = ("first", "second");
        hub.initialize(address(pool), address(this), operators, validators, keys, ids);
        council.updateValidators(validators, keys);
        bytes memory init = profile == Profile.ZoneZero
            ? abi.encodeWithSignature("initialize()")
            : abi.encodeWithSignature("initialize(address)", address(this));
        (bool ok,) = address(reports).call(init);
        assertTrue(ok);
        assertEq(reports.offlineSlashThreshold(), 50);
        hub.stakeFor{value: 1_000_000 ether}(OP);
        hub.stakeFor{value: 1_000_000 ether}(OTHER);
    }

    function _report(uint256 n, bool both) private {
        address[] memory targets = new address[](both ? 2 : 1);
        targets[0] = V;
        if (both) targets[1] = SECOND;
        for (uint256 i; i < n; ++i) {
            vm.roll(vm.getBlockNumber() + 1);
            reports.slashOffline(targets);
        }
    }

    function _count(bool first) private view returns (uint256 count) {
        address key = profile <= Profile.Mainnet ? (first ? V : SECOND) : (first ? OP : OTHER);
        (, count) = reports.getSlashInfo(key);
    }

    function test_slashOffline_duplicate() public {
        address[] memory targets = new address[](2);
        (targets[0], targets[1]) = (V, V);
        if (profile == Profile.ZoneZero) vm.expectRevert(bytes4(keccak256("OncePerBlock()")));
        reports.slashOffline(targets);
        assertEq(_count(true), profile == Profile.ZoneZero ? 0 : 1);
    }

    function test_mitigate_sameBlockAndRemoval() public {
        _report(20, false);
        assertEq(_count(true), 20);
        reports.mitigate();
        assertEq(_count(true), profile <= Profile.Mainnet ? 8 : 20);
        vm.roll(vm.getBlockNumber() + 1);
        reports.mitigate();
        assertEq(_count(true), profile <= Profile.Mainnet ? 0 : 8);
        vm.roll(vm.getBlockNumber() + 1);
        reports.mitigate();
        assertEq(reports.getSlashedValidators().length, 0);
    }

    function test_slashOffline_jailAndRelease() public {
        _report(50, false);
        assertEq(_count(true), 0);
        assertEq(pool.balanceOf(OP), 990_000 ether);
        assertEq(reserve.slashedBalance(), 10_000 ether);
        (uint256 until, bool jailed) = hub.getValidatorJailInfo(OP);
        assertTrue(jailed);
        assertEq(until, block.timestamp + 2 days);
        assertFalse(council.isActiveValidator(V));
        vm.expectRevert(StakeHub.StillInJailPeriod.selector);
        vm.prank(OP);
        hub.unjail();
        vm.warp(until);
        vm.expectRevert(StakeHub.NotEnoughAmount.selector);
        vm.prank(OP);
        hub.unjail();
        hub.stakeFor{value: 10_000 ether}(OP);
        vm.prank(OP);
        hub.unjail();
        assertTrue(hub.isActiveValidator(OP));
        assertFalse(council.isActiveValidator(V));
    }

    function test_slashOffline_unclaimedPayout() public {
        vm.prank(OP);
        hub.unstake(997_000 ether);
        IDelegationPool.UnbondingInfo[] memory queue = pool.getUnbondingInfo(OP);
        uint256 maturity = queue[0].unbondTime;
        vm.warp(maturity);
        _report(50, false);
        assertEq(pool.balanceOf(OP), 0);
        assertEq(reserve.slashedBalance(), 10_000 ether);
        queue = pool.getUnbondingInfo(OP);
        assertEq(queue[0].amount, 990_000 ether);
        assertEq(queue[0].unbondTime, maturity);
    }

    function test_slashOffline_lastValidatorInBatch() public {
        _report(49, true);
        if (profile <= Profile.Mainnet) {
            vm.expectRevert(StakeHub.NotEnoughValidators.selector);
            _report(1, true);
            assertEq(_count(true), 49);
            assertEq(_count(false), 49);
            assertEq(reserve.slashedBalance(), 0);
            assertTrue(council.isActiveValidator(V));
            return;
        }
        _report(1, true);
        assertEq(_count(true), 0);
        assertEq(_count(false), 50);
        assertEq(reserve.slashedBalance(), 10_000 ether);
        assertEq(pool.balanceOf(OTHER), 1_000_000 ether);
        assertTrue(council.isActiveValidator(SECOND));
        vm.roll(vm.getBlockNumber() + 1);
        reports.mitigate();
        if (profile == Profile.Capped) {
            assertEq(_count(false), 38);
        } else {
            assertTrue(IPendingPenalty(address(reports)).isOfflinePenaltyPending(OTHER));
            assertEq(_count(false), 50);
        }
    }
}
